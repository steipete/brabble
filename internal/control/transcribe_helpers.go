package control

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/go-audio/wav"
)

func removeWakeWordLocal(text, word string, aliases []string) string {
	variants := wakeWordVariants(word, aliases)
	fields := strings.Fields(text)
	out := make([]string, 0, len(fields))
	skipped := false
	for _, f := range fields {
		if !skipped && fieldIsWake(f, variants) {
			skipped = true
			continue
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

func gateWakeText(txt, word string, aliases []string, enabled, noWake bool) (string, error) {
	if enabled && !noWake && !textHasWake(txt, word, aliases) {
		return "", fmt.Errorf("wake word %q not found; use --no-wake to override", word)
	}
	if enabled && !noWake {
		txt = removeWakeWordLocal(txt, word, aliases)
	}
	return txt, nil
}

func textHasWake(text, word string, aliases []string) bool {
	lower := strings.ToLower(text)
	for _, variant := range wakeWordVariants(word, aliases) {
		if strings.Contains(lower, variant) {
			return true
		}
	}
	return false
}

func wakeWordVariants(word string, aliases []string) []string {
	variants := []string{strings.ToLower(word)}
	for _, alias := range aliases {
		alias = strings.ToLower(strings.TrimSpace(alias))
		if alias == "" {
			continue
		}
		variants = append(variants, alias)
	}
	return variants
}

func fieldIsWake(field string, variants []string) bool {
	trimmed := strings.Trim(field, " ,.!?;:\"'")
	for _, variant := range variants {
		if strings.EqualFold(trimmed, variant) {
			return true
		}
	}
	return false
}

func resampleLinear(in []float32, srcSR, dstSR int) []float32 {
	if srcSR == dstSR || len(in) == 0 {
		out := make([]float32, len(in))
		copy(out, in)
		return out
	}
	ratio := float64(dstSR) / float64(srcSR)
	outLen := int(float64(len(in))*ratio + 0.9999)
	out := make([]float32, outLen)
	for i := 0; i < outLen; i++ {
		pos := float64(i) / ratio
		idx := int(pos)
		if idx >= len(in)-1 {
			out[i] = in[len(in)-1]
			continue
		}
		frac := float32(pos - float64(idx))
		out[i] = in[idx]*(1-frac) + in[idx+1]*frac
	}
	return out
}

// wavFormatIEEEFloat is the WAV format tag for IEEE float samples.
const wavFormatIEEEFloat = 3

func readWAV16kMono(path string) ([]float32, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	dec := wav.NewDecoder(f)
	if !dec.IsValidFile() {
		return nil, fmt.Errorf("invalid WAV: %s", path)
	}
	format, err := wavSampleFormat(f, dec.WavAudioFormat)
	if err != nil {
		return nil, err
	}
	buf, err := dec.FullPCMBuffer()
	if err != nil {
		return nil, err
	}
	if buf == nil || len(buf.Data) == 0 {
		return nil, fmt.Errorf("empty audio")
	}
	srcSR := buf.Format.SampleRate
	ch := buf.Format.NumChannels
	if ch < 1 {
		return nil, fmt.Errorf("no channels in wav")
	}
	bitDepth := buf.SourceBitDepth
	frames := len(buf.Data) / ch
	mono := make([]float32, frames)
	if format == wavFormatIEEEFloat {
		if bitDepth != 32 {
			return nil, fmt.Errorf("unsupported ieee float wav bit depth %d", bitDepth)
		}
		for i := 0; i < frames; i++ {
			var sum float32
			for c := 0; c < ch; c++ {
				sum += math.Float32frombits(uint32(buf.Data[i*ch+c]))
			}
			mono[i] = sum / float32(ch)
		}
	} else {
		scale, scaleErr := wavFullScale(bitDepth)
		if scaleErr != nil {
			return nil, scaleErr
		}
		for i := 0; i < frames; i++ {
			var sum int64
			for c := 0; c < ch; c++ {
				sample := int64(buf.Data[i*ch+c])
				// 8-bit WAV PCM is unsigned, with 128 at silence.
				if bitDepth == 8 {
					sample -= 128
				}
				sum += sample
			}
			mono[i] = float32(sum) / float32(ch) / scale
		}
	}
	const targetSR = 16000
	if srcSR == targetSR {
		return mono, nil
	}
	return resampleLinear(mono, srcSR, targetSR), nil
}

func wavFullScale(bitDepth int) (float32, error) {
	switch bitDepth {
	case 8, 16, 24, 32:
		return float32(uint64(1) << uint(bitDepth-1)), nil
	default:
		return 0, fmt.Errorf("unsupported wav bit depth %d", bitDepth)
	}
}

// The upstream decoder exposes the outer format tag, but not the extensible subtype.
func wavSampleFormat(f *os.File, format uint16) (uint16, error) {
	if format != 0xfffe {
		if format != 1 && format != wavFormatIEEEFloat {
			return 0, fmt.Errorf("unsupported wav format %d", format)
		}
		return format, nil
	}
	for offset := int64(12); ; {
		var header [8]byte
		if _, err := f.ReadAt(header[:], offset); err != nil {
			return 0, fmt.Errorf("read extensible wav header: %w", err)
		}
		size := int64(binary.LittleEndian.Uint32(header[4:]))
		if string(header[:4]) == "fmt " {
			var data [40]byte
			if size < int64(len(data)) {
				return 0, fmt.Errorf("short extensible wav format")
			}
			if _, err := f.ReadAt(data[:], offset+8); err != nil {
				return 0, err
			}
			extra := int64(binary.LittleEndian.Uint16(data[16:]))
			if extra < 22 || extra > size-18 {
				return 0, fmt.Errorf("invalid extensible wav format size")
			}
			if string(data[28:]) != "\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71" {
				return 0, fmt.Errorf("unsupported extensible wav subtype")
			}
			subtype := binary.LittleEndian.Uint32(data[24:])
			if subtype != 1 && subtype != wavFormatIEEEFloat {
				return 0, fmt.Errorf("unsupported extensible wav subtype %d", subtype)
			}
			return uint16(subtype), nil
		}
		offset += 8 + size + size%2
	}
}
