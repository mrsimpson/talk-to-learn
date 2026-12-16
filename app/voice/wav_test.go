package voice_test

// WHY: the WAV source is if-audio-in for files — the plan's M3 acceptance ("WAV-driven tests
// produce sentence events") and the dev capability test's input. The tests build their own
// small fixtures so the frame geometry is known exactly, and pin the source's refusals: a
// wrong-shaped file fails loudly instead of being silently misread.

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: a minimal 16 kHz mono PCM16 RIFF/WAVE file — the shape the whole audio contract
// shares; the header is written byte-exact so the tests own the geometry.
func writeWAV(t *testing.T, sampleRate, channels, bits int, samples []float32) string {
	t.Helper()
	data := make([]byte, 0, len(samples)*2)
	for _, s := range samples {
		v := int(s * 32768)
		if v > math.MaxInt16 {
			v = math.MaxInt16
		}
		if v < math.MinInt16 {
			v = math.MinInt16
		}
		data = binary.LittleEndian.AppendUint16(data, uint16(int16(v)))
	}
	blockAlign := channels * bits / 8
	total := 4 + (8 + 16) + (8 + len(data))
	hdr := make([]byte, 0, total)
	hdr = append(hdr, "RIFF"...)
	hdr = binary.LittleEndian.AppendUint32(hdr, uint32(total-8))
	hdr = append(hdr, "WAVE"...)
	hdr = append(hdr, "fmt "...)
	hdr = binary.LittleEndian.AppendUint32(hdr, 16)
	hdr = binary.LittleEndian.AppendUint16(hdr, 1) // WHY: 1 is the WAVE_FORMAT_PCM code the shape assumes
	hdr = binary.LittleEndian.AppendUint16(hdr, uint16(channels))
	hdr = binary.LittleEndian.AppendUint32(hdr, uint32(sampleRate))
	hdr = binary.LittleEndian.AppendUint32(hdr, uint32(sampleRate*blockAlign))
	hdr = binary.LittleEndian.AppendUint16(hdr, uint16(blockAlign))
	hdr = binary.LittleEndian.AppendUint16(hdr, uint16(bits))
	hdr = append(hdr, "data"...)
	hdr = binary.LittleEndian.AppendUint32(hdr, uint32(len(data)))
	hdr = append(hdr, data...)

	path := filepath.Join(t.TempDir(), "fixture.wav")
	if err := os.WriteFile(path, hdr, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func TestWAVSourceServesTwentyMsFrames(t *testing.T) {
	// WHY: 1000 samples are three 20 ms frames and a 40-sample tail — the tail is handed
	// over, not dropped or padded: the segmenter carries partial windows anyway.
	samples := make([]float32, 1000)
	for i := range samples {
		samples[i] = []float32{0.5, -0.5, 0.25, 0}[i%4]
	}
	path := writeWAV(t, 16000, 1, 16, samples)
	src, err := voice.NewWAVSource(path)
	if err != nil {
		t.Fatalf("NewWAVSource = %v", err)
	}

	for frame := 0; frame < 3; frame++ {
		got, err := src.Read(context.Background())
		if err != nil {
			t.Fatalf("Read frame %d = %v", frame, err)
		}
		if len(got) != voice.AudioFrameSamples {
			t.Errorf("frame %d = %d samples, want %d", frame, len(got), voice.AudioFrameSamples)
		}
		for i, s := range got {
			want := samples[frame*voice.AudioFrameSamples+i]
			if math.Abs(float64(s-want)) > 1e-6 {
				t.Fatalf("frame %d sample %d = %v, want %v", frame, i, s, want)
			}
		}
	}
	tail, err := src.Read(context.Background())
	if err != nil {
		t.Fatalf("tail Read = %v", err)
	}
	if len(tail) != 40 {
		t.Errorf("tail = %d samples, want 40", len(tail))
	}
	if _, err := src.Read(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("Read after the tail = %v, want io.EOF", err)
	}
}

func TestWAVSourceRejectsGarbage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "garbage.wav")
	if err := os.WriteFile(path, []byte("this is not a wav file at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	if src, err := voice.NewWAVSource(path); err == nil {
		src.Close()
		t.Error("NewWAVSource(garbage) = nil error, want a visible refusal")
	}
}

func TestWAVSourceRejectsWrongShape(t *testing.T) {
	// WHY: the audio contract is 16 kHz mono PCM16 — a file at another rate or shape would be
	// silently misread (the wrong speed, the wrong channels), so the source refuses it.
	cases := map[string]struct{ rate, channels, bits int }{
		"stereo":     {16000, 2, 16},
		"other rate": {44100, 1, 16},
		"8-bit":      {16000, 1, 8},
	}
	for name, c := range cases {
		path := writeWAV(t, c.rate, c.channels, c.bits, []float32{0.5})
		if src, err := voice.NewWAVSource(path); err == nil {
			src.Close()
			t.Errorf("NewWAVSource(%s) = nil error, want a visible refusal", name)
		}
	}
}

func TestWAVSourceMissingFile(t *testing.T) {
	if src, err := voice.NewWAVSource(filepath.Join(t.TempDir(), "absent.wav")); err == nil {
		src.Close()
		t.Error("NewWAVSource(absent) = nil error, want a visible failure")
	}
}
