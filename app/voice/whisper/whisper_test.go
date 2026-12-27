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

	"github.com/mrsimpson/talk-to-learn/app/voice/stt"
	"github.com/mrsimpson/talk-to-learn/app/voice/whisper"
)

// WHY: the compile pin — the pin IS the contract.
var _ stt.STT = (*whisper.Client)(nil)

// WHY: the engine's vocabulary is ISO 639-1 codes — the composition root translates the
// configured display names ("German" → "de"); the tests speak the engine's language.
func pair() whisper.Config {
	return whisper.Config{MotherTongue: "en", TargetLanguage: "de"}
}

func TestNewRejectsAMissingModel(t *testing.T) {
	client, err := whisper.New(filepath.Join(t.TempDir(), "absent.bin"), pair())
	if err == nil {
		client.Close()
		t.Fatal("New(absent) = nil error, want a visible failure: a missing model must not surface later as a panic")
	}
	if client != nil {
		t.Errorf("New(absent) = %+v, want a nil client beside the error", client)
	}
}

// WHY: the pair is validated at load, before any model is read — an empty code would otherwise
// surface only on the first utterance (a silent gate miss for the mother tongue: every
// detection "outside" the pair would re-run the target forever).
func TestNewRejectsAnIncompletePair(t *testing.T) {
	for name, cfg := range map[string]whisper.Config{
		"empty":       {},
		"mother only": {TargetLanguage: "de"},
		"target only": {MotherTongue: "en"},
	} {
		t.Run(name, func(t *testing.T) {
			// WHY: an absent model path on purpose — the pair check must fire first, so the
			// error names the pair, not the model.
			client, err := whisper.New(filepath.Join(t.TempDir(), "absent.bin"), cfg)
			if err == nil {
				client.Close()
				t.Fatalf("New with pair %+v = nil error, want a visible rejection at load", cfg)
			}
			if !strings.Contains(err.Error(), "language") {
				t.Errorf("New error = %q, want it to name the language problem", err)
			}
		})
	}
}

// WHY: an unknown code is caught at load too — the binding only knows the language table, and a
// code outside it would otherwise surface on the first out-of-pair utterance.
func TestNewRejectsUnknownLanguageCodes(t *testing.T) {
	model := realModel(t, "ggml-small.bin")
	for name, cfg := range map[string]whisper.Config{
		"unknown mother": {MotherTongue: "xx", TargetLanguage: "de"},
		"unknown target": {MotherTongue: "en", TargetLanguage: "zz"},
	} {
		t.Run(name, func(t *testing.T) {
			client, err := whisper.New(model, cfg)
			if err == nil {
				client.Close()
				t.Fatalf("New with pair %+v = nil error, want a visible rejection at load", cfg)
			}
			if !strings.Contains(strings.ToLower(err.Error()), "language") {
				t.Errorf("New error = %q, want it to name the language problem", err)
			}
		})
	}
}

func TestTranscribeRealModelTurnsTheFixtureSentenceIntoWords(t *testing.T) {
	model := realModel(t, "ggml-small.bin")

	samples := readWAV16kMono(t, filepath.Join("testdata", "brot.wav"))
	client, err := whisper.New(model, pair())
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
	// WHY: the fixture has exactly five words. Whisper emits sub-word pieces ("Br" + "ot") and
	// special tokens ("[_BEG_]", "[_TT_86]"); the merge rule — a new word starts at a token with
	// a leading space, punctuation rides with its word — must deliver five clean words. The M3.1
	// judge's first pin passed vacuously (every word at -10 ms satisfies end >= start), so the
	// timestamps get their own hard floor here.
	wantWords := []string{"Ich", "möchte", "ein", "Brot", "kaufen."}
	if len(got.Words) != len(wantWords) {
		t.Fatalf("Words = %+v, want exactly %d words %q: sub-word pieces must be merged and special tokens filtered", got.Words, len(wantWords), wantWords)
	}
	for i, w := range got.Words {
		if w.Text != wantWords[i] {
			t.Errorf("word %d = %q, want %q", i, w.Text, wantWords[i])
		}
		if strings.ContainsAny(w.Text, "[]") {
			t.Errorf("word %q carries bracket characters: special tokens must not reach the port", w.Text)
		}
		if w.Confidence <= 0 || w.Confidence > 1 {
			t.Errorf("word %q confidence = %v, want a probability in (0, 1]", w.Text, w.Confidence)
		}
		if w.Start < 0 {
			t.Errorf("word %q starts at %v, want a non-negative time: -10 ms means token timestamps were never enabled", w.Text, w.Start)
		}
		if w.End <= w.Start {
			t.Errorf("word %q spans %v..%v, want the end after the start", w.Text, w.Start, w.End)
		}
		if i > 0 && w.Start < got.Words[i-1].Start {
			t.Errorf("word %q starts (%v) before its predecessor (%v): the timestamps must not go backwards", w.Text, w.Start, got.Words[i-1].Start)
		}
	}
	// WHY: the merge rule's two observable choices need their own pins — the M3.1b re-judge
	// reconstructed mutants that dropped the last-piece end update or overwrote the confidence
	// with the last piece, and both survived the loop above. Measured: Brot spans 880 ms–1.18 s
	// (the end of its last piece "ot") and its confidence is min(0.979, 0.993) = 0.979. The
	// thresholds leave drift room and kill the mutants: the end mutant measures 1.01 s (the
	// first piece's end), the confidence mutant 0.993.
	for _, w := range got.Words {
		if w.Text != "Brot" {
			continue
		}
		if w.End < 1100*time.Millisecond {
			t.Errorf("word %q ends at %v, want >= 1.1s: the merged word spans to the end of its LAST piece, not the first (measured 1.18 s; the mutant keeping the first piece's end measures 1.01 s)", w.Text, w.End)
		}
		if w.Confidence >= 0.99 {
			t.Errorf("word %q confidence = %v, want < 0.99: the merged word takes the MINIMUM of its pieces, not the last one (measured 0.979; the mutant taking the last piece measures 0.993)", w.Text, w.Confidence)
		}
	}
}

// WHY: the user's decision (2026-12-18): the system operates in the pair only. An utterance
// whisper detects outside the pair is never passed through — it is re-run with the target
// forced. This pin exercises the re-run mechanism with a real model: the German fixture against
// the pair {en, fr} — the detection (de) sits outside the pair, so the adapter must re-run with
// fr forced and answer a well-formed transcript. The mechanism is the pin, not the quality of
// the forced French: the audio is German, and the point is that the gate re-ran instead of
// emitting the German transcript of a third-language detection.
func TestTranscribeRealModelRerunsAnOutOfPairUtteranceWithTheTarget(t *testing.T) {
	model := realModel(t, "ggml-small.bin")
	samples := readWAV16kMono(t, filepath.Join("testdata", "brot.wav"))
	client, err := whisper.New(model, whisper.Config{MotherTongue: "en", TargetLanguage: "fr"})
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	defer client.Close()

	got, err := client.Transcribe(context.Background(), samples)
	if err != nil {
		t.Fatalf("Transcribe = %v, want the re-run transcript, no error", err)
	}
	if strings.TrimSpace(got.Text) == "" {
		t.Errorf("Transcribe = %+v, want a non-empty transcript: the forced re-run must produce text", got)
	}
	for i, w := range got.Words {
		if w.Start < 0 || w.End <= w.Start || w.Confidence <= 0 || w.Confidence > 1 || strings.ContainsAny(w.Text, "[]") {
			t.Errorf("word %d = %+v: re-run words must be well-formed", i, w)
		}
	}
}

// WHY: the M3.1 judge found Transcribe(nil) panicking inside the binding, which takes &data[0];
// a VAD flush can hand an empty segment to the voice, and a crash is not a visible error. The
// contract now rejects empty audio (app/voice/stt_test.go); this pin holds the adapter to it.
func TestTranscribeRealModelRejectsEmptyAudio(t *testing.T) {
	model := realModel(t, "ggml-small.bin")
	client, err := whisper.New(model, pair())
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	defer client.Close()

	for name, in := range map[string][]float32{"nil": nil, "empty": {}} {
		got, err := client.Transcribe(context.Background(), in)
		if err == nil {
			t.Errorf("Transcribe(%s) = %+v, nil: want a visible rejection of empty audio", name, got)
		}
		if got.Text != "" || len(got.Words) != 0 {
			t.Errorf("Transcribe(%s) = %+v, want the zero transcript beside the error", name, got)
		}
	}
}

// WHY: a clipped segment — a VAD flush that cut short — is legal input for the voice; whisper
// must answer it visibly, with an error or a well-formed transcript, and never crash. The M3.1
// judge never saw this case because the empty-input panic aborted the scratch run first.
func TestTranscribeRealModelAnswersSubSecondAudio(t *testing.T) {
	model := realModel(t, "ggml-small.bin")
	// WHY: 8000 samples are half a second at 16 kHz — short enough that whisper may refuse,
	// long enough that a panic instead of an answer would be a real bug for the voice.
	short := readWAV16kMono(t, filepath.Join("testdata", "brot.wav"))[:8000]
	client, err := whisper.New(model, pair())
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	defer client.Close()

	got, err := client.Transcribe(context.Background(), short)
	if err != nil {
		return
	}
	for i, w := range got.Words {
		if w.Start < 0 || w.End <= w.Start || w.Confidence <= 0 || w.Confidence > 1 || strings.ContainsAny(w.Text, "[]") {
			t.Errorf("word %d = %+v: sub-second words must be well-formed", i, w)
		}
	}
}

// WHY: the M3.2 judge's open question — the silero adapter crashed on use after Close, so the
// whisper adapter's behavior on the same path gets pinned. The binding releases the model and
// its context methods report the release, so Transcribe after Close must answer visibly; this
// pin keeps that behavior pinned against future changes.
func TestTranscribeRealModelAfterCloseReactsVisibly(t *testing.T) {
	model := realModel(t, "ggml-small.bin")
	samples := readWAV16kMono(t, filepath.Join("testdata", "brot.wav"))
	client, err := whisper.New(model, pair())
	if err != nil {
		t.Fatalf("New(%s) = %v", model, err)
	}
	client.Close()

	got, err := client.Transcribe(context.Background(), samples)
	if err == nil {
		t.Errorf("Transcribe after Close = %+v, nil: want a visible error, never a crash or a silent success", got)
	}
	if got.Text != "" || len(got.Words) != 0 {
		t.Errorf("Transcribe after Close = %+v, want the zero transcript beside the error", got)
	}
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
