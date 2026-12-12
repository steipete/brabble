package control

import (
	"encoding/binary"
	"math"
	"os"
	"strings"
	"testing"

	"brabble/internal/config"

	"github.com/go-audio/audio"
	"github.com/go-audio/wav"
)

func TestRemoveWakeWordLocal(t *testing.T) {
	cases := []struct {
		text   string
		word   string
		expect string
	}{
		{"clawd make it so", "clawd", "make it so"},
		{"hey ClAwD computer", "clawd", "hey computer"},
		{"clawd, launch torpedo", "clawd", "launch torpedo"},
		{"we said clawd twice clawd", "clawd", "we said twice clawd"},
		{"no wake here", "clawd", "no wake here"},
	}
	for _, c := range cases {
		if got := removeWakeWordLocal(c.text, c.word, nil); got != c.expect {
			t.Fatalf("removeWakeWordLocal(%q)=%q want %q", c.text, got, c.expect)
		}
	}
}

func TestGateWakeTextUsesAliases(t *testing.T) {
	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("default config: %v", err)
	}
	if len(cfg.Wake.Aliases) == 0 || !strings.EqualFold(cfg.Wake.Aliases[0], "claude") {
		t.Fatalf("default aliases = %v, want claude", cfg.Wake.Aliases)
	}

	t.Run("alias only", func(t *testing.T) {
		got, err := gateWakeText("claude open the door", cfg.Wake.Word, cfg.Wake.Aliases, cfg.Wake.Enabled, false)
		if err != nil {
			t.Fatalf("alias-only transcript rejected: %v", err)
		}
		if got != "open the door" {
			t.Fatalf("alias-only hook text = %q", got)
		}
	})

	t.Run("alias and word", func(t *testing.T) {
		got, err := gateWakeText("claude, clawd open the door", cfg.Wake.Word, cfg.Wake.Aliases, cfg.Wake.Enabled, false)
		if err != nil {
			t.Fatalf("alias plus word rejected: %v", err)
		}
		if got != "clawd open the door" {
			t.Fatalf("hook text kept the alias: %q", got)
		}
	})

	t.Run("primary word", func(t *testing.T) {
		got, err := gateWakeText("clawd open the door", cfg.Wake.Word, cfg.Wake.Aliases, true, false)
		if err != nil || got != "open the door" {
			t.Fatalf("primary word: text=%q err=%v", got, err)
		}
	})

	t.Run("missing wake", func(t *testing.T) {
		_, err := gateWakeText("open the door", cfg.Wake.Word, cfg.Wake.Aliases, true, false)
		if err == nil {
			t.Fatal("expected missing wake word to fail")
		}
	})

	t.Run("no-wake", func(t *testing.T) {
		got, err := gateWakeText("open the door", cfg.Wake.Word, cfg.Wake.Aliases, true, true)
		if err != nil || got != "open the door" {
			t.Fatalf("no-wake: text=%q err=%v", got, err)
		}
	})

	t.Run("wake disabled", func(t *testing.T) {
		got, err := gateWakeText("claude open the door", "clawd", []string{"claude"}, false, false)
		if err != nil || got != "claude open the door" {
			t.Fatalf("disabled wake: text=%q err=%v", got, err)
		}
	})

	t.Run("blank alias", func(t *testing.T) {
		_, err := gateWakeText("open the door", "clawd", []string{" ", ""}, true, false)
		if err == nil {
			t.Fatal("blank alias matched every transcript")
		}
	})
}

func TestResampleLinearLength(t *testing.T) {
	in := []float32{0, 1, 2, 3}
	out := resampleLinear(in, 16000, 8000)
	if len(out) != 2 {
		t.Fatalf("downsample length got %d", len(out))
	}
	out = resampleLinear(in, 8000, 16000)
	if len(out) != 8 {
		t.Fatalf("upsample length got %d", len(out))
	}
}

func TestResampleLinearEnds(t *testing.T) {
	in := []float32{0, 10}
	out := resampleLinear(in, 1000, 2000)
	if out[0] != 0 || out[len(out)-1] != 10 {
		t.Fatalf("endpoints not preserved: %v", out)
	}
}

func TestReadWAV16kMonoResamples(t *testing.T) {
	tmp := t.TempDir() + "/test.wav"
	sr := 8000
	ch := 2
	// 4 frames stereo: L,R pairs (non-cancelling)
	data := []int{1000, 900, 2000, 1900, 3000, 2900, 4000, 3900}
	buf := &audio.IntBuffer{
		Data:           data,
		Format:         &audio.Format{SampleRate: sr, NumChannels: ch},
		SourceBitDepth: 16,
	}
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	enc := wav.NewEncoder(f, sr, 16, ch, 1)
	if err := enc.Write(buf); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := readWAV16kMono(tmp)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(out) != len(data)/ch*2 { // upsample 8k -> 16k doubles frames
		t.Fatalf("expected %d samples got %d", len(data)/ch*2, len(out))
	}
	// Ensure non-zero energy somewhere
	max := float32(0)
	for _, v := range out {
		if v < 0 {
			v = -v
		}
		if v > max {
			max = v
		}
	}
	if max == 0 {
		t.Fatalf("expected some energy after resample, got all zeros")
	}
}

func TestReadWAV16kMonoScalesByBitDepth(t *testing.T) {
	cases := []struct {
		name     string
		bitDepth int
		samples  []int
		want     []float32
	}{
		{
			name:     "16-bit signed",
			bitDepth: 16,
			samples:  []int{16384, -16384, 0},
			want:     []float32{0.5, -0.5, 0},
		},
		{
			name:     "8-bit unsigned",
			bitDepth: 8,
			samples:  []int{128, 192, 255, 0},
			want:     []float32{0, 0.5, 127.0 / 128.0, -1},
		},
		{
			name:     "24-bit signed",
			bitDepth: 24,
			samples:  []int{1 << 22, -(1 << 22), 0},
			want:     []float32{0.5, -0.5, 0},
		},
		{
			name:     "32-bit signed",
			bitDepth: 32,
			samples:  []int{1 << 30, -(1 << 30), 0},
			want:     []float32{0.5, -0.5, 0},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writePCMWav(t, tc.bitDepth, 1, 16000, tc.samples)
			got, err := readWAV16kMono(path)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("len %d, want %d (%v)", len(got), len(tc.want), got)
			}
			for i := range tc.want {
				if !nearFloat32(got[i], tc.want[i]) {
					t.Fatalf("sample %d = %g, want %g (all %v)", i, got[i], tc.want[i], got)
				}
			}
		})
	}
}

func writePCMWav(t *testing.T, bitDepth, channels, sampleRate int, samples []int) string {
	t.Helper()
	path := t.TempDir() + "/clip.wav"
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	buf := &audio.IntBuffer{
		Data:           samples,
		Format:         &audio.Format{SampleRate: sampleRate, NumChannels: channels},
		SourceBitDepth: bitDepth,
	}
	enc := wav.NewEncoder(f, sampleRate, bitDepth, channels, 1)
	if err := enc.Write(buf); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadWAV16kMonoIEEEFloat(t *testing.T) {
	want := []float32{0.5, -0.25, 1.0}
	path := writeFloatWav(t, 1, 16000, want)
	got, err := readWAV16kMono(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("len %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if !nearFloat32(got[i], want[i]) {
			t.Fatalf("sample %d = %g, want %g (all %v)", i, got[i], want[i], got)
		}
	}
}

func writeFloatWav(t *testing.T, channels, sampleRate int, samples []float32) string {
	t.Helper()
	path := t.TempDir() + "/float.wav"
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	pcm := make([]int, len(samples))
	for i, sample := range samples {
		pcm[i] = int(int32(math.Float32bits(sample)))
	}
	buf := &audio.IntBuffer{
		Data:           pcm,
		Format:         &audio.Format{SampleRate: sampleRate, NumChannels: channels},
		SourceBitDepth: 32,
	}
	enc := wav.NewEncoder(f, sampleRate, 32, channels, 3)
	if err := enc.Write(buf); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func nearFloat32(got, want float32) bool {
	diff := got - want
	if diff < 0 {
		diff = -diff
	}
	return diff < 0.0001
}

func TestReadWAV16kMonoIEEEFloatStereoResamples(t *testing.T) {
	path := writeFloatWav(t, 2, 8000, []float32{0.5, -0.25, 1, 0.5})
	got, err := readWAV16kMono(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []float32{0.125, 0.4375, 0.75, 0.75}
	if len(got) != len(want) {
		t.Fatalf("samples = %v", got)
	}
	for i := range want {
		if !nearFloat32(got[i], want[i]) {
			t.Fatalf("sample %d = %g, want %g", i, got[i], want[i])
		}
	}
}

func TestReadWAV16kMonoExtensibleFloat(t *testing.T) {
	path := writeFloatWav(t, 1, 16000, []float32{0.5, -0.25, 1})
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	extension := make([]byte, 24)
	binary.LittleEndian.PutUint16(extension, 22)
	binary.LittleEndian.PutUint16(extension[2:], 32)
	copy(extension[8:], []byte{3, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71})
	binary.LittleEndian.PutUint32(raw[4:], uint32(len(raw)-8+len(extension)))
	binary.LittleEndian.PutUint32(raw[16:], 40)
	binary.LittleEndian.PutUint16(raw[20:], 0xfffe)
	extended := append(append(append([]byte{}, raw[:36]...), extension...), raw[36:]...)
	if err := os.WriteFile(path, extended, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := readWAV16kMono(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []float32{0.5, -0.25, 1}
	for i := range want {
		if !nearFloat32(got[i], want[i]) {
			t.Fatalf("sample %d = %g, want %g", i, got[i], want[i])
		}
	}
}
