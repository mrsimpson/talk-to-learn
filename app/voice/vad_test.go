package voice_test

// WHY: if-vad (chapter 5) promises the speech probability of one window of audio. This suite
// pins the contract against a fake — plain data in, plain data out, errors visible, Reset part
// of the port — so every implementation, including the silero adapter, is measured on the same
// surface. Reset exists because the VAD model is stateful: without it between utterances, one
// sentence's state leaks into the next (agentic-office's tests saw lost and merged sentences
// before the reset landed).

import (
	"errors"
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/voice/vad"
)

type fakeVAD struct {
	script  []float32
	errs    []error
	i       int
	resets  int
	lastWin []float32
}

func (f *fakeVAD) Process(window []float32) (float32, error) {
	f.lastWin = window
	if f.i < len(f.errs) && f.errs[f.i] != nil {
		err := f.errs[f.i]
		f.i++
		return 0, err
	}
	p := float32(0)
	if f.i < len(f.script) {
		p = f.script[f.i]
	}
	f.i++
	return p, nil
}

func (f *fakeVAD) Reset() { f.resets++ }

// WHY: the port defines what "one window" means — 512 samples of 16 kHz mono audio are 32 ms,
// the Silero window; callers and implementations slice by this size.
func TestVADWindowIsTheContractSize(t *testing.T) {
	if vad.VADWindowSamples != 512 {
		t.Errorf("VADWindowSamples = %d, want 512: the port defines the window (32 ms at 16 kHz, the Silero window)", vad.VADWindowSamples)
	}
}

func TestVADContractProbabilitiesTravelVerbatim(t *testing.T) {
	script := []float32{0.9, 0.1, 0.7}
	f := &fakeVAD{script: script}
	var detector vad.VAD = f

	for i, want := range script {
		window := make([]float32, vad.VADWindowSamples)
		window[0] = 0.5
		got, err := detector.Process(window)
		if err != nil {
			t.Fatalf("Process window %d = %v, want the scripted probability", i, err)
		}
		if got != want {
			t.Errorf("Process window %d = %v, want %v: the probability travels verbatim", i, got, want)
		}
		if len(f.lastWin) != vad.VADWindowSamples || !reflect.DeepEqual(f.lastWin, window) {
			t.Errorf("Process received %d samples, want the caller's %d-sample window untouched", len(f.lastWin), vad.VADWindowSamples)
		}
	}
}

func TestVADContractErrorsTravelVisibly(t *testing.T) {
	boom := errors.New("vad failed")
	f := &fakeVAD{script: []float32{0.8}, errs: []error{nil, boom}}
	var detector vad.VAD = f

	w := make([]float32, vad.VADWindowSamples)
	if _, err := detector.Process(w); err != nil {
		t.Fatalf("first Process = %v, want success", err)
	}
	p, err := detector.Process(w)
	if !errors.Is(err, boom) {
		t.Errorf("second Process error = %v, want %v: a failed window must be visible, never a silent zero", err, boom)
	}
	if p != 0 {
		t.Errorf("second Process probability = %v, want 0 beside the error", p)
	}
}

func TestVADContractResetIsPartOfThePort(t *testing.T) {
	f := &fakeVAD{script: []float32{0.6, 0.2}}
	var detector vad.VAD = f
	w := make([]float32, vad.VADWindowSamples)

	if _, err := detector.Process(w); err != nil {
		t.Fatalf("first Process = %v", err)
	}
	detector.Reset()
	if f.resets != 1 {
		t.Errorf("Reset calls = %d, want 1: Reset is part of the port — the model's state leaks across utterances without it", f.resets)
	}
	if _, err := detector.Process(w); err != nil {
		t.Errorf("Process after Reset = %v, want the port usable again", err)
	}
}
