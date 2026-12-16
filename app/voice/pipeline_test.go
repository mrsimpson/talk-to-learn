package voice_test

// WHY: the plan's M3 acceptance — WAV-driven tests produce sentence events. The pipeline is
// the turn pipeline inside the voice block (ADR 0003): frames in, events out — a transcribed
// sentence or the end of a turn. The rule tests run on fakes and a fake clock, so every field
// of every event is pinned exactly; the real-model test (opt-in via TALK_TO_LEARN_MODELS) runs
// the same flow on the real engines.

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: a scripted clock — the pipeline measures stage durations on it, so the tests pin those
// durations exactly instead of racing the wall clock.
type fakeClock struct {
	times []time.Time
	i     int
}

func (c *fakeClock) Now() time.Time {
	t := c.times[c.i]
	if c.i < len(c.times)-1 {
		c.i++
	}
	return t
}

// WHY: 96 frames of 320 samples are exactly 60 windows: 10 speech, then silence. The sentence
// cuts at window 25 (512 ms of silence past the last voiced window at 320 ms), and the turn
// ends at window 47 — the first window whose end (1536 ms) is past lastVoiced + TurnSilence.
func TestPipelineTurnsFramesIntoEvents(t *testing.T) {
	frames := make([][]float32, 96)
	for i := range frames {
		frames[i] = make([]float32, voice.AudioFrameSamples)
	}
	src := &scriptSource{frames: frames}
	f := &fakeVAD{script: append(speech(10), silence(50)...)}
	stt := &fakeSTT{result: voice.Transcript{Text: "Hallo Welt", Words: []voice.Word{{Text: "Hallo", Start: 0, End: 500 * time.Millisecond, Confidence: 0.9}}}}
	clock := &fakeClock{times: []time.Time{time.Time{}, time.Time{}.Add(250 * time.Millisecond)}}
	p := voice.NewPipeline(src, f, stt, segmenterTestConfig(), clock)

	ev, err := p.Next(context.Background())
	if err != nil {
		t.Fatalf("first Next = %v", err)
	}
	if ev.Kind != voice.EventTranscript {
		t.Errorf("first event Kind = %q, want %q", ev.Kind, voice.EventTranscript)
	}
	if ev.Transcript.Text != "Hallo Welt" || len(ev.Transcript.Words) != 1 {
		t.Errorf("first event Transcript = %+v, want the STT's result verbatim", ev.Transcript)
	}
	if ev.SpeechEnd != 10*windowDur {
		t.Errorf("SpeechEnd = %v, want %v: the end of the last voiced window", ev.SpeechEnd, 10*windowDur)
	}
	if ev.EndedAt != 26*windowDur {
		t.Errorf("EndedAt = %v, want %v: the end of the window where the cut fired", ev.EndedAt, 26*windowDur)
	}
	if ev.Took != 250*time.Millisecond {
		t.Errorf("Took = %v, want 250 ms: the stage duration measured on the injected clock", ev.Took)
	}
	if len(stt.last) != 26*voice.VADWindowSamples {
		t.Errorf("STT received %d samples, want %d: the sentence from the pre-roll through the cut", len(stt.last), 26*voice.VADWindowSamples)
	}

	ev, err = p.Next(context.Background())
	if err != nil {
		t.Fatalf("second Next = %v", err)
	}
	if ev.Kind != voice.EventTurnEnd {
		t.Errorf("second event Kind = %q, want %q", ev.Kind, voice.EventTurnEnd)
	}
	if ev.SpeechEnd != 10*windowDur || ev.EndedAt != 48*windowDur {
		t.Errorf("turn-end = SpeechEnd %v (want %v), EndedAt %v (want %v)", ev.SpeechEnd, 10*windowDur, ev.EndedAt, 48*windowDur)
	}

	if _, err := p.Next(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("third Next = %v, want io.EOF: the stream ended and the flush handed nothing", err)
	}
}

// WHY: the plan's M3 acceptance, on the real fixture: the WAV file drives the pipeline to a
// sentence event. The fake VAD scripts 30 speech windows and then defaults to silence — the
// file's own tail is silence too — so the sentence cuts at window 45 and the transcript event
// carries the STT's text.
func TestPipelineWAVDrivenProducesSentenceEvents(t *testing.T) {
	src, err := voice.NewWAVSource(filepath.Join("..", "whisper", "testdata", "brot.wav"))
	if err != nil {
		t.Fatalf("NewWAVSource = %v", err)
	}
	defer src.Close()
	f := &fakeVAD{script: speech(30)}
	stt := &fakeSTT{result: voice.Transcript{Text: "Ich möchte ein Brot kaufen."}}
	clock := &fakeClock{times: []time.Time{time.Time{}, time.Time{}.Add(100 * time.Millisecond)}}
	p := voice.NewPipeline(src, f, stt, segmenterTestConfig(), clock)

	ev, err := p.Next(context.Background())
	if err != nil {
		t.Fatalf("Next = %v", err)
	}
	if ev.Kind != voice.EventTranscript {
		t.Fatalf("event Kind = %q, want %q", ev.Kind, voice.EventTranscript)
	}
	if ev.Transcript.Text != "Ich möchte ein Brot kaufen." {
		t.Errorf("Transcript.Text = %q, want the STT's text", ev.Transcript.Text)
	}
	if ev.SpeechEnd != 30*windowDur || ev.EndedAt != 46*windowDur {
		t.Errorf("event = SpeechEnd %v (want %v), EndedAt %v (want %v)", ev.SpeechEnd, 30*windowDur, ev.EndedAt, 46*windowDur)
	}
	if len(stt.last) != 46*voice.VADWindowSamples {
		t.Errorf("STT received %d samples, want %d", len(stt.last), 46*voice.VADWindowSamples)
	}
	// WHY: the file's silence tail is shorter than the turn silence, so the turn is still
	// armed when the stream ends — and stream end IS turn end: the flush hands the marker
	// (the rule pinned by the segmenter's own tests), and only then io.EOF.
	ev, err = p.Next(context.Background())
	if err != nil {
		t.Fatalf("next Next = %v", err)
	}
	if ev.Kind != voice.EventTurnEnd {
		t.Fatalf("second event Kind = %q, want %q: the flush ends the armed turn", ev.Kind, voice.EventTurnEnd)
	}
	if ev.SpeechEnd != 30*windowDur || ev.EndedAt <= 46*windowDur {
		t.Errorf("flush marker = SpeechEnd %v (want %v), EndedAt %v (want past the cut at %v)", ev.SpeechEnd, 30*windowDur, ev.EndedAt, 46*windowDur)
	}
	if _, err := p.Next(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("third Next = %v, want io.EOF", err)
	}
}

func TestPipelineErrorsTravel(t *testing.T) {
	// WHY: a failed VAD window stops the stream visibly — the pump logs and moves on instead
	// of cutting on a guess.
	frames := make([][]float32, 2)
	for i := range frames {
		frames[i] = make([]float32, voice.AudioFrameSamples)
	}
	vadF := &fakeVAD{script: []float32{0.9}, errs: []error{errors.New("vad failed")}}
	p := voice.NewPipeline(&scriptSource{frames: frames}, vadF, &fakeSTT{}, segmenterTestConfig(), &fakeClock{times: []time.Time{time.Time{}}})
	if _, err := p.Next(context.Background()); err == nil || !strings.Contains(err.Error(), "vad failed") {
		t.Errorf("Next with a failing VAD = %v, want the VAD's error", err)
	}

	// WHY: a failed transcription stops the stream visibly too — a sentence without its text
	// is not an event the conductor can use.
	cut := append(speech(10), silence(16)...)
	frames = make([][]float32, 42)
	for i := range frames {
		frames[i] = make([]float32, voice.AudioFrameSamples)
	}
	sttF := &fakeSTT{err: errors.New("model failed")}
	p = voice.NewPipeline(&scriptSource{frames: frames}, &fakeVAD{script: cut}, sttF, segmenterTestConfig(), &fakeClock{times: []time.Time{time.Time{}}})
	if _, err := p.Next(context.Background()); err == nil || !strings.Contains(err.Error(), "model failed") {
		t.Errorf("Next with a failing STT = %v, want the STT's error", err)
	}
}
