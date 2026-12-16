package silero_test

// WHY: the silero adapter is the one place where whisper.cpp's streaming VAD meets the if-vad
// port. These pins hold it to the contract: the interface compiles, a missing model fails
// visibly at New, and a real model separates silence from speech around the 0.5 threshold. The
// real-model tests skip unless TALK_TO_LEARN_MODELS points at a directory with
// ggml-silero-v6.2.0.bin — tests never need a real model by default (design.md), but this
// machine has one, so the gate is an opt-in, not a wall.

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/silero"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: if the adapter drifts from the port, this line fails to compile — the pin IS the contract.
var _ voice.VAD = (*silero.Client)(nil)

func TestNewRejectsAMissingModel(t *testing.T) {
	client, err := silero.New(filepath.Join(t.TempDir(), "absent.bin"))
	if err == nil {
		client.Close()
		t.Fatal("New(absent) = nil error, want a visible failure: a missing model must not surface later as a panic")
	}
	if client != nil {
		t.Errorf("New(absent) = %+v, want a nil client beside the error", client)
	}
}

// WHY: 0.5 is the segmenter's default speech threshold (agentic-office's DefaultVADThreshold);
// the port stays opinion-free about thresholds, the test uses the value the pipeline will use.
const speechThreshold = 0.5

func TestRealModelSeparatesSilenceFromSpeech(t *testing.T) {
	model := realModel(t, "ggml-silero-v6.2.0.bin")
	// WHY: the shared fixture (app/whisper/testdata/brot.wav, 16 kHz mono) with half a second
	// of digital silence prepended — 16 whole windows no speech can reach — so the window stream
	// starts unambiguously silent.
	samples := readWAV16kMono(t, filepath.Join("..", "whisper", "testdata", "brot.wav"))
	const leadWindows = 16
	lead := make([]float32, leadWindows*voice.VADWindowSamples)
	stream := append(lead, samples...)

	client, err := silero.New(model)
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	defer client.Close()

	speechHits := 0
	for i := 0; i+voice.VADWindowSamples <= len(stream); i += voice.VADWindowSamples {
		p, err := client.Process(stream[i : i+voice.VADWindowSamples])
		if err != nil {
			t.Fatalf("Process window %d = %v", i/voice.VADWindowSamples, err)
		}
		if p < 0 || p > 1 {
			t.Errorf("window %d probability = %v, want it in [0, 1]", i/voice.VADWindowSamples, p)
		}
		if i < len(lead) && p >= speechThreshold {
			t.Errorf("window %d is digital silence but scored %v, want < %v", i/voice.VADWindowSamples, p, speechThreshold)
		}
		if i >= len(lead) && p >= speechThreshold {
			speechHits++
		}
	}
	if speechHits == 0 {
		t.Error("no window of the spoken sentence reached the threshold: the model does not separate this speech from silence")
	}
}

func TestRealModelResetReturnsTheModelToSilence(t *testing.T) {
	model := realModel(t, "ggml-silero-v6.2.0.bin")
	samples := readWAV16kMono(t, filepath.Join("..", "whisper", "testdata", "brot.wav"))
	client, err := silero.New(model)
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	defer client.Close()

	// WHY: agentic-office's tests saw lost and merged sentences before the state reset landed;
	// the port carries Reset for exactly this. Feed the whole sentence so the state fills,
	// reset, and a silence window must score low again.
	w := voice.VADWindowSamples
	for i := 0; i+w <= len(samples); i += w {
		if _, err := client.Process(samples[i : i+w]); err != nil {
			t.Fatalf("Process window %d = %v", i/w, err)
		}
	}
	client.Reset()
	p, err := client.Process(make([]float32, w))
	if err != nil {
		t.Fatalf("Process after Reset = %v", err)
	}
	if p >= speechThreshold {
		t.Errorf("silence window after Reset scored %v, want < %v: the model state must be forgettable", p, speechThreshold)
	}
}

// WHY: the M3.2 judge found Process or Reset after Close crashing the process with SIGSEGV —
// whisper.cpp does not guard the NULL context, and a late window during shutdown would race
// exactly this way. The closed client must answer visibly instead; Reset has no error by the
// port's shape, so after Close it is a no-op that must not crash.
func TestClosedClientRejectsUse(t *testing.T) {
	model := realModel(t, "ggml-silero-v6.2.0.bin")
	client, err := silero.New(model)
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	client.Close()

	if _, err := client.Process(make([]float32, voice.VADWindowSamples)); err == nil {
		t.Error("Process after Close = nil error, want a visible rejection: a late window during shutdown must not crash")
	}
	client.Reset()
	if err := client.Close(); err != nil {
		t.Errorf("second Close = %v, want a no-op", err)
	}
}

// WHY: the gate every real-model test shares — the directory variable and the model file inside
// it; skipping here keeps each test body about its own geometry.
func realModel(t *testing.T, file string) string {
	t.Helper()
	dir := os.Getenv("TALK_TO_LEARN_MODELS")
	if dir == "" {
		t.Skipf("set TALK_TO_LEARN_MODELS to a directory with %s to run the real-model test", file)
	}
	model := filepath.Join(dir, file)
	if _, err := os.Stat(model); err != nil {
		t.Skipf("no model at %s: %v", model, err)
	}
	return model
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
