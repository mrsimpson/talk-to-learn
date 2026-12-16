package voice_test

// WHY: if-stt promises (chapter 5) that one sentence of audio becomes words with timestamps and
// confidence. This suite pins the contract's plain-data shape with a fake, so every
// implementation — including the whisper adapter — is measured against the same surface.

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the fake answers with a fixed transcript or a fixed error and records what it received —
// the contract's whole surface is data in and data out.
type fakeSTT struct {
	result voice.Transcript
	err    error
	calls  int
	last   []float32
}

func (f *fakeSTT) Transcribe(_ context.Context, samples []float32) (voice.Transcript, error) {
	f.calls++
	f.last = samples
	return f.result, f.err
}

func TestSTTContractShape(t *testing.T) {
	samples := []float32{0, 0.5, -0.5, 0}
	want := voice.Transcript{
		Text: "Ich möchte ein Brot kaufen.",
		Words: []voice.Word{
			{Text: "Ich", Start: 0, End: 300 * time.Millisecond, Confidence: 0.9},
			{Text: "möchte", Start: 300 * time.Millisecond, End: 700 * time.Millisecond, Confidence: 0.8},
		},
	}
	var stt voice.STT = &fakeSTT{result: want}

	got, err := stt.Transcribe(context.Background(), samples)
	if err != nil {
		t.Fatalf("Transcribe = %v, want the fixed transcript", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Transcribe = %+v, want %+v: the words travel verbatim with timestamps and confidence", got, want)
	}
}

func TestSTTContractErrorsTravel(t *testing.T) {
	boom := errors.New("model failed")
	var stt voice.STT = &fakeSTT{err: boom}

	got, err := stt.Transcribe(context.Background(), nil)
	if !errors.Is(err, boom) {
		t.Errorf("Transcribe error = %v, want the implementation's error: a failed transcription must be visible, never an empty success", err)
	}
	if got.Text != "" || len(got.Words) != 0 {
		t.Errorf("Transcribe = %+v, want the zero transcript beside the error", got)
	}
}

func TestSTTContractSamplesArriveUnmodified(t *testing.T) {
	samples := []float32{0.25, -0.75, 0}
	f := &fakeSTT{result: voice.Transcript{Text: "x"}}
	var stt voice.STT = f

	if _, err := stt.Transcribe(context.Background(), samples); err != nil {
		t.Fatalf("Transcribe = %v", err)
	}
	if !reflect.DeepEqual(f.last, samples) {
		t.Errorf("samples received = %v, want the caller's slice untouched: %v", f.last, samples)
	}
}
