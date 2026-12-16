package whisper_test

// WHY: the whisper adapter is the one place where whisper.cpp meets the STT port. These pins
// hold it to the contract: the interface compiles, a missing model fails visibly at New, and a
// real sentence becomes words with timestamps and confidence. The real-model test skips unless
// TALK_TO_LEARN_MODELS points at a directory with ggml-small.bin — tests never need a real
// model by default (design.md), but this machine has one, so the gate is an opt-in, not a wall.

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice"
	"github.com/mrsimpson/talk-to-learn/app/whisper"
)

// WHY: if the adapter drifts from the port, this line fails to compile — the pin IS the contract.
var _ voice.STT = (*whisper.Client)(nil)

func TestNewRejectsAMissingModel(t *testing.T) {
	client, err := whisper.New(filepath.Join(t.TempDir(), "absent.bin"))
	if err == nil {
		client.Close()
		t.Fatal("New(absent) = nil error, want a visible failure: a missing model must not surface later as a panic")
	}
	if client != nil {
		t.Errorf("New(absent) = %+v, want a nil client beside the error", client)
	}
}

func TestTranscribeRealModelTurnsTheFixtureSentenceIntoWords(t *testing.T) {
	dir := os.Getenv("TALK_TO_LEARN_MODELS")
	if dir == "" {
		t.Skip("set TALK_TO_LEARN_MODELS to a directory with ggml-small.bin to run the real-model test")
	}
	model := filepath.Join(dir, "ggml-small.bin")
	if _, err := os.Stat(model); err != nil {
		t.Skipf("no model at %s: %v", model, err)
	}

	samples := readWAV16kMono(t, filepath.Join("testdata", "brot.wav"))
	client, err := whisper.New(model)
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	defer client.Close()

	got, err := client.Transcribe(context.Background(), samples)
	if err != nil {
		t.Fatalf("Transcribe = %v", err)
	}
	if !strings.Contains(got.Text, "Brot") || !strings.Contains(got.Text, "kaufen") {
		t.Errorf("Text = %q, want it to contain the spoken sentence \"Ich möchte ein Brot kaufen.\"", got.Text)
	}
	if len(got.Words) == 0 {
		t.Fatal("Words is empty: the contract promises words with timestamps and confidence")
	}
	for i, w := range got.Words {
		if w.Text == "" {
			t.Errorf("word %d is empty", i)
		}
		if w.Confidence <= 0 || w.Confidence > 1 {
			t.Errorf("word %q confidence = %v, want a probability in (0, 1]", w.Text, w.Confidence)
		}
		if w.End < w.Start {
			t.Errorf("word %q spans %v..%v, want end >= start", w.Text, w.Start, w.End)
		}
		if i > 0 && w.Start < got.Words[i-1].End-time.Millisecond/2 {
			t.Errorf("word %q starts (%v) before its predecessor ends (%v) beyond a half-millisecond tolerance", w.Text, w.Start, got.Words[i-1].End)
		}
	}
}

// WHY: the fixture and the audio port share one shape — 16 kHz mono PCM16 — so the parser
// reads exactly that and nothing else; a fixture in another shape fails loudly here instead
// of being silently misread.
func readWAV16kMono(t *testing.T, path string) []float32 {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		t.Fatalf("%s is not a RIFF/WAVE file", path)
	}
	for i := 12; i+8 <= len(raw); {
		id := string(raw[i : i+4])
		size := int(binary.LittleEndian.Uint32(raw[i+4 : i+8]))
		if id == "data" {
			body := raw[i+8 : i+8+min(size, len(raw)-i-8)]
			if len(body)%2 != 0 {
				body = body[:len(body)-1]
			}
			out := make([]float32, len(body)/2)
			for j := range out {
				out[j] = float32(int16(binary.LittleEndian.Uint16(body[2*j:]))) / 32768
			}
			return out
		}
		i += 8 + size
		if size%2 != 0 {
			i++
		}
	}
	t.Fatalf("%s has no data chunk", path)
	return nil
}
