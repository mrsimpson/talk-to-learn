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
	"github.com/mrsimpson/talk-to-learn/app/voice/audioin"
	"github.com/mrsimpson/talk-to-learn/app/voice/stt"
	"github.com/mrsimpson/talk-to-learn/app/voice/vad"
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
		frames[i] = make([]float32, audioin.AudioFrameSamples)
	}
	src := &scriptSource{frames: frames}
	f := &fakeVAD{script: append(speechWindows(10), silence(50)...)}
	stt := &fakeSTT{result: stt.Transcript{Text: "Hallo Welt", Words: []stt.Word{{Text: "Hallo", Start: 0, End: 500 * time.Millisecond, Confidence: 0.9}}}}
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
	if len(stt.last) != 26*vad.VADWindowSamples {
		t.Errorf("STT received %d samples, want %d: the sentence from the pre-roll through the cut", len(stt.last), 26*vad.VADWindowSamples)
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
	src, err := voice.NewWAVSource(filepath.Join("whisper", "testdata", "brot.wav"))
	if err != nil {
		t.Fatalf("NewWAVSource = %v", err)
	}
	defer src.Close()
	f := &fakeVAD{script: speechWindows(30)}
	stt := &fakeSTT{result: stt.Transcript{Text: "Ich möchte ein Brot kaufen."}}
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
	if len(stt.last) != 46*vad.VADWindowSamples {
		t.Errorf("STT received %d samples, want %d", len(stt.last), 46*vad.VADWindowSamples)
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
	if ev.SpeechEnd != 30*windowDur {
		t.Errorf("flush marker SpeechEnd = %v, want %v: the last voiced window", ev.SpeechEnd, 30*windowDur)
	}
	// WHY: the flush marker ends where the stream ended — the exact duration of the fixture
	// (29729 samples at 16 kHz), not merely "past the cut": the segmenter pins the marker's
	// EndedAt as the stream time, and a looser bound would pass an implementation stamping
	// any later time. Regenerating the fixture re-pins this loudly.
	if ev.EndedAt != 1858062500 {
		t.Errorf("flush marker EndedAt = %v, want 1858062500ns: the stream duration of brot.wav (29729 samples)", ev.EndedAt)
	}
	if _, err := p.Next(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("third Next = %v, want io.EOF", err)
	}
}

// WHY: the M3.5a judge's P2 — segments that Push returns alongside an error were discarded,
// so a sentence that completed before the failing window was lost. With frames of four
// windows, the cut (window 26) and the VAD failure (window 27) land in the same batch: the
// transcript event must still be delivered, and the error returned once, after it.
func TestPipelineKeepsSegmentsAlongsideAnError(t *testing.T) {
	// WHY: 2048-sample frames — four windows per batch. Real sources honour the port's 20 ms
	// promise, but the segmenter carries any batch shape, and the error path needs the cut and
	// the failure in ONE batch — with one-window batches they never share one (the M3.5a
	// judge's reproduction used 2048-sample frames for exactly this).
	frames := make([][]float32, 7)
	for i := range frames {
		frames[i] = make([]float32, 2048)
	}
	// WHY: windows 0-10 speech, 11-26 silence — the cut fires at window 26 (512 ms of
	// silence); window 27 fails. The script's last value is never read (the error fires).
	script := append(speechWindows(11), silence(16)...)
	script = append(script, 0.1)
	errs := make([]error, 28)
	errs[27] = errors.New("vad boom")
	f := &fakeVAD{script: script, errs: errs}
	stt := &fakeSTT{result: stt.Transcript{Text: "Ein Satz"}}
	clock := &fakeClock{times: []time.Time{time.Time{}, time.Time{}.Add(250 * time.Millisecond)}}
	p := voice.NewPipeline(&scriptSource{frames: frames}, f, stt, segmenterTestConfig(), clock)

	ev, err := p.Next(context.Background())
	if err != nil {
		t.Fatalf("first Next = %v, want the sentence that completed before the failure", err)
	}
	if ev.Kind != voice.EventTranscript {
		t.Errorf("first event Kind = %q, want %q: the batch's completed sentence is not lost to the error", ev.Kind, voice.EventTranscript)
	}
	if ev.SpeechEnd != 11*windowDur || ev.EndedAt != 27*windowDur {
		t.Errorf("event = SpeechEnd %v (want %v), EndedAt %v (want %v)", ev.SpeechEnd, 11*windowDur, ev.EndedAt, 27*windowDur)
	}
	if len(stt.last) != 27*vad.VADWindowSamples {
		t.Errorf("STT received %d samples, want %d", len(stt.last), 27*vad.VADWindowSamples)
	}
	// WHY: the error follows the events its batch produced — returned once, visibly.
	got, err := p.Next(context.Background())
	if !errors.Is(err, f.errs[27]) {
		t.Errorf("second Next error = %v, want the VAD's failure", err)
	}
	if got.Kind != "" {
		t.Errorf("second Next event = %+v, want the zero event beside the error", got)
	}
}

// WHY: the judge's second P2 scenario — with TurnSilence equal to EndSilence (the segmenter's
// clamp), the sentence and the turn-end marker land in the SAME batch; an STT failure on the
// sentence must not take the marker with it, or the conductor never learns the turn ended.
func TestPipelineSurvivesAnSTTFailureAndStillEndsTheTurn(t *testing.T) {
	frames := make([][]float32, 42)
	for i := range frames {
		frames[i] = make([]float32, audioin.AudioFrameSamples)
	}
	f := &fakeVAD{script: append(speechWindows(10), silence(16)...)}
	stt := &fakeSTT{err: errors.New("stt boom")}
	cfg := segmenterTestConfig()
	cfg.TurnSilence = cfg.EndSilence
	p := voice.NewPipeline(&scriptSource{frames: frames}, f, stt, cfg, &fakeClock{times: []time.Time{time.Time{}}})

	ev, err := p.Next(context.Background())
	if err != nil {
		t.Fatalf("first Next = %v, want the turn-end marker", err)
	}
	if ev.Kind != voice.EventTurnEnd {
		t.Fatalf("first event Kind = %q, want %q: the marker beside a failed sentence survives", ev.Kind, voice.EventTurnEnd)
	}
	if ev.SpeechEnd != 10*windowDur || ev.EndedAt != 26*windowDur {
		t.Errorf("marker = SpeechEnd %v (want %v), EndedAt %v (want %v)", ev.SpeechEnd, 10*windowDur, ev.EndedAt, 26*windowDur)
	}
	// WHY: the STT error follows — the sentence it belonged to is dropped, its event cannot
	// be built.
	got, err := p.Next(context.Background())
	if err == nil || !strings.Contains(err.Error(), "stt boom") {
		t.Errorf("second Next error = %v, want the STT's failure", err)
	}
	if got.Kind != "" {
		t.Errorf("second Next event = %+v, want the zero event beside the error", got)
	}
}

// WHY: the M3.5a judge's P3 — a cancelled context must stop the pipeline at the top of the
// loop, before the next frame is read, even when the source never blocks (the WAV source).
func TestPipelineStopsOnCancelledContext(t *testing.T) {
	frames := [][]float32{make([]float32, audioin.AudioFrameSamples)}
	p := voice.NewPipeline(&scriptSource{frames: frames}, &fakeVAD{script: []float32{0.9}},
		&fakeSTT{result: stt.Transcript{Text: "x"}}, segmenterTestConfig(), &fakeClock{times: []time.Time{time.Time{}}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got, err := p.Next(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Next with a cancelled context = (%+v, %v), want the context error", got, err)
	}
	if got.Kind != "" {
		t.Errorf("event = %+v, want the zero event beside the error", got)
	}
}

// WHY: a failed VAD window is visible — the error is returned once, after the events the
// failing batch produced, and the pipeline can continue; the voice logs and moves on instead of
// cutting on a guess.
func TestPipelineErrorsTravel(t *testing.T) {
	frames := make([][]float32, 2)
	for i := range frames {
		frames[i] = make([]float32, audioin.AudioFrameSamples)
	}
	vadF := &fakeVAD{script: []float32{0.9}, errs: []error{errors.New("vad failed")}}
	p := voice.NewPipeline(&scriptSource{frames: frames}, vadF, &fakeSTT{}, segmenterTestConfig(), &fakeClock{times: []time.Time{time.Time{}}})
	if _, err := p.Next(context.Background()); err == nil || !strings.Contains(err.Error(), "vad failed") {
		t.Errorf("Next with a failing VAD = %v, want the VAD's error", err)
	}

	// WHY: a failed transcription drops that sentence — its event cannot be built — and the
	// error is returned once, after the batch's remaining events.
	cut := append(speechWindows(10), silence(16)...)
	frames = make([][]float32, 42)
	for i := range frames {
		frames[i] = make([]float32, audioin.AudioFrameSamples)
	}
	sttF := &fakeSTT{err: errors.New("model failed")}
	p = voice.NewPipeline(&scriptSource{frames: frames}, &fakeVAD{script: cut}, sttF, segmenterTestConfig(), &fakeClock{times: []time.Time{time.Time{}}})
	if _, err := p.Next(context.Background()); err == nil || !strings.Contains(err.Error(), "model failed") {
		t.Errorf("Next with a failing STT = %v, want the STT's error", err)
	}
}

// WHY: the M3.5a-b judge's P2 — the design is "held once, then the pipeline continues", and
// the sticky mutant (heldErr never cleared) survived every test: each error test read at most
// one Next after the error. This one reads PAST it: a VAD failure between two sentences, then
// the error exactly once, then the second sentence and the marker still arriving.
func TestPipelineContinuesAfterAnError(t *testing.T) {
	// WHY: 2048-sample frames (four windows per batch); windows 0-9 speech, 10-25 silence —
	// the first cut at window 25; window 26 preroll; window 27 fails (its batch's remaining
	// windows drop with the backlog); windows 28-36 the second sentence, 37-52 its silence —
	// the second cut at window 52; the marker at window 74 (past lastVoiced + TurnSilence).
	frames := make([][]float32, 19)
	for i := range frames {
		frames[i] = make([]float32, 2048)
	}
	script := append(speechWindows(10), silence(16)...)
	// WHY: window 26 is silence (preroll after the cut), window 27 the failure — its script
	// value is never read, because the error fires first.
	script = append(script, 0.1, 0.1)
	script = append(script, speechWindows(9)...)
	script = append(script, silence(39)...)
	errs := make([]error, len(script))
	errs[27] = errors.New("vad boom")
	f := &fakeVAD{script: script, errs: errs}
	stt := &fakeSTT{result: stt.Transcript{Text: "Zwei Sätze"}}
	p := voice.NewPipeline(&scriptSource{frames: frames}, f, stt, segmenterTestConfig(),
		&fakeClock{times: []time.Time{time.Time{}, time.Time{}.Add(100 * time.Millisecond)}})

	// WHY: the first sentence arrives before the error.
	ev, err := p.Next(context.Background())
	if err != nil || ev.Kind != voice.EventTranscript {
		t.Fatalf("first Next = (%+v, %v), want the first transcript", ev, err)
	}
	if ev.SpeechEnd != 10*windowDur || ev.EndedAt != 26*windowDur {
		t.Errorf("first transcript = SpeechEnd %v (want %v), EndedAt %v (want %v)", ev.SpeechEnd, 10*windowDur, ev.EndedAt, 26*windowDur)
	}
	// WHY: the error comes once — between the two sentences.
	_, err = p.Next(context.Background())
	if !errors.Is(err, f.errs[27]) {
		t.Fatalf("second Next = %v, want the VAD's failure", err)
	}
	// WHY: and the pipeline CONTINUES — the second sentence and the marker still arrive. A
	// sticky error would repeat the failure here instead.
	ev, err = p.Next(context.Background())
	if err != nil || ev.Kind != voice.EventTranscript {
		t.Fatalf("third Next = (%+v, %v), want the second transcript: the pipeline continues after the error", ev, err)
	}
	if ev.SpeechEnd != 37*windowDur || ev.EndedAt != 53*windowDur {
		t.Errorf("second transcript = SpeechEnd %v (want %v), EndedAt %v (want %v)", ev.SpeechEnd, 37*windowDur, ev.EndedAt, 53*windowDur)
	}
	ev, err = p.Next(context.Background())
	if err != nil || ev.Kind != voice.EventTurnEnd {
		t.Fatalf("fourth Next = (%+v, %v), want the turn-end marker", ev, err)
	}
	if ev.SpeechEnd != 37*windowDur || ev.EndedAt != 75*windowDur {
		t.Errorf("marker = SpeechEnd %v (want %v), EndedAt %v (want %v)", ev.SpeechEnd, 37*windowDur, ev.EndedAt, 75*windowDur)
	}
	// WHY: the error appeared exactly once — nothing after it repeats.
	for i := 0; i < 3; i++ {
		got, err := p.Next(context.Background())
		if errors.Is(err, f.errs[27]) {
			t.Fatalf("the VAD error was delivered again at Next#%d: heldErr must be cleared once returned", i+5)
		}
		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("Next#%d = (%+v, %v), want io.EOF at the end", i+5, got, err)
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
}

// WHY: the M3.5a-b judge's P3 — a cancelled context with PENDING events is unpinned: the
// ctx check sits before the pending delivery, so a cancelled run returns the ctx error and the
// pending events stay queued (delivered later on a live context, not lost).
func TestPipelineCancelledContextWithPendingEvents(t *testing.T) {
	// WHY: TurnSilence == EndSilence puts the sentence and the marker in ONE batch, so a
	// two-event queue exists when the context is cancelled after the first event.
	frames := make([][]float32, 42)
	for i := range frames {
		frames[i] = make([]float32, audioin.AudioFrameSamples)
	}
	f := &fakeVAD{script: append(speechWindows(10), silence(16)...)}
	stt := &fakeSTT{result: stt.Transcript{Text: "Ein Satz"}}
	cfg := segmenterTestConfig()
	cfg.TurnSilence = cfg.EndSilence
	p := voice.NewPipeline(&scriptSource{frames: frames}, f, stt, cfg, &fakeClock{times: []time.Time{time.Time{}}})

	ev, err := p.Next(context.Background())
	if err != nil || ev.Kind != voice.EventTranscript {
		t.Fatalf("first Next = (%+v, %v), want the transcript", ev, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := p.Next(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Next with a cancelled context = (%+v, %v), want the context error before any pending event", got, err)
	}
	// WHY: the pending marker is not lost — a live context delivers it.
	ev, err = p.Next(context.Background())
	if err != nil || ev.Kind != voice.EventTurnEnd {
		t.Fatalf("Next on a live context = (%+v, %v), want the pending marker", ev, err)
	}
	if _, err := p.Next(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("last Next = %v, want io.EOF", err)
	}
}

// WHY: the M3.5a-b judge's P3 — a second error in the same batch was dropped silently under
// first-wins, and last-wins was unobservable: a failed transcription AND a failed window in
// one batch must BOTH be visible. The errors are joined.
func TestPipelineJoinsErrorsFromOneBatch(t *testing.T) {
	// WHY: the same geometry as the keeps-segments test — the cut at window 25, the VAD
	// failure at window 27 — but the transcription of the cut sentence fails too.
	frames := make([][]float32, 7)
	for i := range frames {
		frames[i] = make([]float32, 2048)
	}
	script := append(speechWindows(10), silence(16)...)
	script = append(script, 0.1, 0.1)
	errs := make([]error, len(script))
	errs[27] = errors.New("vad boom")
	sttErr := errors.New("stt boom")
	p := voice.NewPipeline(&scriptSource{frames: frames}, &fakeVAD{script: script, errs: errs},
		&fakeSTT{err: sttErr}, segmenterTestConfig(), &fakeClock{times: []time.Time{time.Time{}}})

	_, err := p.Next(context.Background())
	if !errors.Is(err, sttErr) {
		t.Errorf("error = %v, want the STT failure visible", err)
	}
	if !errors.Is(err, errs[27]) {
		t.Errorf("error = %v, want the VAD failure visible too: both errors of the batch are joined, not first-wins", err)
	}
}

// WHY: the wiring-cycle input (the M3.5a-b judge's point 10): the event carries SpeechStart
// and an explicit anchor for Samples[0]'s stream time — word times are relative to Samples
// and include the pre-roll, so the adapter maps them to stream time through the anchor. The
// anchor is the segmenter's buffer start, NOT EndedAt − len(Samples): a Push error leaves a
// gap in the audio, and that derivation would drift.
func TestPipelineEventsCarryTheSpeechAndSamplesAnchors(t *testing.T) {
	// WHY: 4 silence windows (the 128 ms pre-roll), 10 speech, 16 silence — the cut at
	// window 29.
	frames := make([][]float32, 48)
	for i := range frames {
		frames[i] = make([]float32, audioin.AudioFrameSamples)
	}
	f := &fakeVAD{script: append(silence(4), append(speechWindows(10), silence(16)...)...)}
	stt := &fakeSTT{result: stt.Transcript{Text: "Ein Satz"}}
	p := voice.NewPipeline(&scriptSource{frames: frames}, f, stt, segmenterTestConfig(),
		&fakeClock{times: []time.Time{time.Time{}, time.Time{}.Add(50 * time.Millisecond)}})

	ev, err := p.Next(context.Background())
	if err != nil {
		t.Fatalf("Next = %v", err)
	}
	if ev.Kind != voice.EventTranscript {
		t.Fatalf("event Kind = %q, want %q", ev.Kind, voice.EventTranscript)
	}
	if ev.SpeechStart != 4*windowDur {
		t.Errorf("SpeechStart = %v, want %v: the first voiced window", ev.SpeechStart, 4*windowDur)
	}
	if ev.SamplesStart != 0 {
		t.Errorf("SamplesStart = %v, want 0: the buffer starts at the pre-roll — the anchor word times map through", ev.SamplesStart)
	}
}
