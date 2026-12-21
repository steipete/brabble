package control

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"github.com/go-audio/audio"
	"github.com/go-audio/wav"
)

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
	path := writePCMWav(t, 16, 2, 8000, []int{1000, 900, 2000, 1900, 3000, 2900, 4000, 3900})
	out, err := readWAV16kMono(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 8 || out[0] != 950.0/32768 || out[1] != 1450.0/32768 {
		t.Fatalf("unexpected downmix or resampling: %v", out)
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
