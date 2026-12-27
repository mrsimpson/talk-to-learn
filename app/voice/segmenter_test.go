package voice_test

// WHY: the voice block owns the endpointing rules (chapter 5): a stream of VAD probabilities
// becomes sentence segments and turn-end markers. The segmenter is pure logic over the if-vad
// port, so every rule is tested with scripted probability sequences — no microphone, no model
// (design.md). The geometry follows the agentic-office ears, whose segmenter earned its
// thresholds in live use: a sentence ends after EndSilence of silence, a turn ends after
// TurnSilence since the last speech, and a pause between the two ends the sentence but NOT
// the turn — the hesitation case F3 is built on.

import (
	"errors"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice"
	"github.com/mrsimpson/talk-to-learn/app/voice/vad"
)

// WHY: the window the tests speak in — 512 samples at 16 kHz, 32 ms; every expected timestamp
// below is a count of these.
var windowDur = time.Duration(vad.VADWindowSamples) * time.Second / voice.SampleRate

func segmenterTestConfig() voice.SegmenterConfig {
	return voice.SegmenterConfig{
		Threshold:    0.5,
		NegThreshold: 0.35,
		EndSilence:   500 * time.Millisecond,
		TurnSilence:  1200 * time.Millisecond,
		MinSpeech:    250 * time.Millisecond,
		MaxSpeech:    25 * time.Second,
		PreRoll:      300 * time.Millisecond,
	}
}

// WHY: one batch per push — the samples' content never matters to the fake VAD, only the
// scripted probabilities; `at` is the stream time of the batch's last sample, the contract's
// timing anchor.
func pushProbs(t *testing.T, f *fakeVAD, seg *voice.Segmenter, at *time.Duration, probs ...float32) []voice.Segment {
	t.Helper()
	f.script = append(f.script, probs...)
	samples := make([]float32, len(probs)*vad.VADWindowSamples)
	*at += time.Duration(len(probs)) * windowDur
	got, err := seg.Push(samples, *at)
	if err != nil {
		t.Fatalf("Push(%d windows) = %v", len(probs), err)
	}
	return got
}

func speechWindows(n int) []float32 {
	probs := make([]float32, n)
	for i := range probs {
		probs[i] = 0.9
	}
	return probs
}

func silence(n int) []float32 {
	probs := make([]float32, n)
	for i := range probs {
		probs[i] = 0.1
	}
	return probs
}

// WHY: the central promise — a sentence ends after EndSilence of silence, with the pre-roll
// prepended, the speech duration counted over the voiced windows only, and the timing anchors
// on the windows themselves (window k covers [k*32, (k+1)*32) ms).
func TestSegmenterSentenceEndsAfterEndSilence(t *testing.T) {
	// WHY: windows 0-3 are the pre-roll (128 ms), windows 4-13 the speech, windows 14-29 the
	// silence; the cut fires at window 29 when the silence reaches 512 ms >= 500 ms.
	probs := append(silence(4), append(speechWindows(10), silence(16)...)...)
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	got := pushProbs(t, f, seg, &at, probs...)
	if len(got) != 1 {
		t.Fatalf("segments = %+v, want exactly one sentence", got)
	}
	s := got[0]
	if s.TurnEnd {
		t.Error("a sentence segment must not carry the turn-end marker")
	}
	if s.SpeechStart != 4*windowDur {
		t.Errorf("SpeechStart = %v, want %v: the first voiced window, after the pre-roll", s.SpeechStart, 4*windowDur)
	}
	// WHY: the anchor the wiring cycle needs — SamplesStart is the buffer's start (the
	// pre-roll at window 0), NOT the first voiced window: word times are relative to Samples
	// and include the pre-roll, so the adapter maps them through this anchor.
	if s.SamplesStart != 0 {
		t.Errorf("SamplesStart = %v, want 0: the buffer starts at the pre-roll, before the first voiced window", s.SamplesStart)
	}
	if s.SpeechEnd != 14*windowDur {
		t.Errorf("SpeechEnd = %v, want %v: the end of the last voiced window", s.SpeechEnd, 14*windowDur)
	}
	if s.EndedAt != 30*windowDur {
		t.Errorf("EndedAt = %v, want %v: the end of the window where the silence rule fired", s.EndedAt, 30*windowDur)
	}
	if s.Speech != 10*windowDur {
		t.Errorf("Speech = %v, want %v: the voiced windows only", s.Speech, 10*windowDur)
	}
	if len(s.Samples) != 30*vad.VADWindowSamples {
		t.Errorf("Samples = %d samples, want %d: the pre-roll plus every window up to the cut", len(s.Samples), 30*vad.VADWindowSamples)
	}
	if f.resets != 1 {
		t.Errorf("VAD resets = %d, want 1: the sentence ended, the model state must not leak into the next", f.resets)
	}
}

// WHY: the acceptance case — a pause longer than EndSilence but shorter than TurnSilence ends
// the sentence and does NOT end the turn; the turn ends only when the longer silence elapses,
// and the marker carries no audio and stays behind the sentence.
func TestSegmenterLongPauseEndsTheSentenceButNotTheTurn(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	// WHY: 10 speech windows (0-9), then 20 silence windows: the cut fires at window 25
	// (512 ms of silence), the pause at the batch's end is 640 ms — past EndSilence, well
	// short of TurnSilence.
	got := pushProbs(t, f, seg, &at, append(speechWindows(10), silence(20)...)...)
	if len(got) != 1 {
		t.Fatalf("segments = %+v, want exactly the sentence and no turn-end", got)
	}
	s := got[0]
	if s.TurnEnd {
		t.Fatal("the pause is shorter than TurnSilence: a turn-end marker here would cut the learner off mid-thought")
	}
	if s.Speech != 10*windowDur || s.SpeechStart != 0 || s.SpeechEnd != 10*windowDur || s.EndedAt != 26*windowDur {
		t.Errorf("sentence = %+v, want speech %v starting 0 ending %v, ended at %v", s, 10*windowDur, 10*windowDur, 26*windowDur)
	}

	// WHY: the silence continues; the turn ends when 1200 ms elapsed since the last voiced
	// window (320 ms) — window 47's end (1536 ms) is the first window past 320+1200.
	got = pushProbs(t, f, seg, &at, silence(18)...)
	if len(got) != 1 {
		t.Fatalf("turn-end segments = %+v, want exactly one marker", got)
	}
	m := got[0]
	if !m.TurnEnd {
		t.Fatalf("segment = %+v, want the turn-end marker", m)
	}
	if len(m.Samples) != 0 {
		t.Errorf("turn-end marker carries %d samples, want none", len(m.Samples))
	}
	if m.SpeechEnd != 10*windowDur || m.EndedAt != 48*windowDur {
		t.Errorf("marker = %+v, want SpeechEnd %v (the last voiced window) and EndedAt %v", m, 10*windowDur, 48*windowDur)
	}

	// WHY: the turn is over; more silence must not produce a second marker.
	if got := pushProbs(t, f, seg, &at, silence(5)...); len(got) != 0 {
		t.Errorf("segments after the turn ended = %+v, want none", got)
	}
}

// WHY: clicks and coughs — a cut sentence with less speech than MinSpeech is dropped, and the
// drop still resets the VAD state; a dropped sentence does not make the system wait for a
// turn-end that will never come.
func TestSegmenterDropsShortSentences(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	if got := pushProbs(t, f, seg, &at, append(speechWindows(3), silence(16)...)...); len(got) != 0 {
		t.Errorf("segments = %+v, want none: 96 ms of speech is below the 250 ms floor", got)
	}
	if f.resets != 1 {
		t.Errorf("VAD resets = %d, want 1: the cut happened, the state must not leak", f.resets)
	}
	// WHY: 40 windows are 1280 ms — past the 1200 ms TurnSilence, so a turn-end armed by the
	// drop (or by the speech onset) would fire inside this stretch. The M3.4a judge found the
	// old 10-window tail (832 ms) too short to catch either mutant.
	if got := pushProbs(t, f, seg, &at, silence(40)...); len(got) != 0 {
		t.Errorf("segments after the drop = %+v, want none: a dropped sentence does not arm the turn-end", got)
	}
}

// WHY: a window between the two thresholds is neither speech nor silence (Silero's own rule) —
// the M3.4a judge found no pin for it, and F3's hesitation tolerance leans on the gap: a
// hesitant learner hovers between the thresholds without cutting the sentence.
func TestSegmenterBetweenThresholdsIsNeitherSpeechNorSilence(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	hover := make([]float32, 16)
	for i := range hover {
		// WHY: 0.4 sits between NegThreshold (0.35) and Threshold (0.5) — the config above
		// makes such a window neither speech nor silence.
		hover[i] = 0.4
	}
	// WHY: 10 speech windows, then 16 hover windows — longer than EndSilence, yet the silence
	// clock must not run and no speech may accrue, so nothing cuts here.
	if got := pushProbs(t, f, seg, &at, append(speechWindows(10), hover...)...); len(got) != 0 {
		t.Errorf("segments during the hover = %+v, want none: a window between the thresholds is neither", got)
	}
	// WHY: 5 more speech windows, then the silence that cuts: one sentence of 15 voiced
	// windows spanning the hover.
	got := pushProbs(t, f, seg, &at, append(speechWindows(5), silence(16)...)...)
	if len(got) != 1 {
		t.Fatalf("segments = %+v, want the one sentence after the hover", got)
	}
	s := got[0]
	if s.Speech != 15*windowDur {
		t.Errorf("Speech = %v, want %v: the hover added neither speech nor silence", s.Speech, 15*windowDur)
	}
	if len(s.Samples) != 47*vad.VADWindowSamples {
		t.Errorf("Samples = %d samples, want %d: every window from onset to the cut", len(s.Samples), 47*vad.VADWindowSamples)
	}
}

// WHY: a rambling sentence is cut at MaxSpeech while the speaker goes on — the cut segment is
// delivered, the speaking state survives (no VAD reset, no turn-end between the pieces).
func TestSegmenterMaxSpeechCutsWhileTheSpeakerGoesOn(t *testing.T) {
	f := &fakeVAD{}
	cfg := segmenterTestConfig()
	cfg.MaxSpeech = 300 * time.Millisecond
	seg := voice.NewSegmenter(f, cfg)
	at := time.Duration(0)

	got := pushProbs(t, f, seg, &at, speechWindows(20)...)
	if len(got) != 2 {
		t.Fatalf("segments = %+v, want the two pieces of the rambling sentence", got)
	}
	first, second := got[0], got[1]
	if first.TurnEnd || second.TurnEnd {
		t.Error("a max-speech cut is not a turn-end")
	}
	if first.SpeechStart != 0 || first.SpeechEnd != 10*windowDur || first.EndedAt != 10*windowDur {
		t.Errorf("first piece = %+v, want 0..%v ended at %v", first, 10*windowDur, 10*windowDur)
	}
	if second.SpeechStart != 10*windowDur || second.SpeechEnd != 20*windowDur {
		t.Errorf("second piece = %+v, want it to continue at %v", second, 10*windowDur)
	}
	// WHY: the anchor must survive the cut — the second piece's buffer starts at the cut
	// (10*windowDur), equal to its SpeechStart (no pre-roll after a cut). A stale anchor (the
	// first piece's 0) or an off-by-one-window anchor would misplace every word time after the
	// cut by the first piece's length.
	if first.SamplesStart != 0 {
		t.Errorf("first piece SamplesStart = %v, want 0: speech from the stream start, no pre-roll", first.SamplesStart)
	}
	if second.SamplesStart != 10*windowDur {
		t.Errorf("second piece SamplesStart = %v, want %v: the buffer restarts at the cut, not at the first piece's start", second.SamplesStart, 10*windowDur)
	}
	if second.SamplesStart != second.SpeechStart {
		t.Errorf("second piece SamplesStart = %v, want it to equal SpeechStart %v: no pre-roll after a max-speech cut", second.SamplesStart, second.SpeechStart)
	}
	if f.resets != 0 {
		t.Errorf("VAD resets = %d, want 0: the speaker never stopped, the state must survive the cut", f.resets)
	}
}

// WHY: the mic delivers frames, not windows — samples that do not fill a window are carried
// until they do, and a window is processed exactly once.
func TestSegmenterCarriesPartialWindows(t *testing.T) {
	f := &fakeVAD{script: []float32{0.1, 0.9}}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	push := func(n int) []voice.Segment {
		at += time.Duration(n) * time.Second / voice.SampleRate
		got, err := seg.Push(make([]float32, n), at)
		if err != nil {
			t.Fatalf("Push(%d) = %v", n, err)
		}
		return got
	}
	if got := push(100); len(got) != 0 || f.i != 0 {
		t.Errorf("push(100) = %+v with %d windows processed, want no window before 512 samples", got, f.i)
	}
	if got := push(412); len(got) != 0 || f.i != 1 {
		t.Errorf("push(412 more) = %+v with %d windows processed, want the carried window processed once", got, f.i)
	}
	if got := push(vad.VADWindowSamples); len(got) != 0 || f.i != 2 {
		t.Errorf("push(512) = %+v with %d windows processed, want the second window", got, f.i)
	}
}

// WHY: a failed window is visible and stops the batch — the voice logs and moves on instead of
// cutting on a guess.
func TestSegmenterErrorsTravel(t *testing.T) {
	f := &fakeVAD{script: []float32{0.9}, errs: []error{nil, errors.New("vad failed")}}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	f.script = append(f.script, 0.9)
	samples := make([]float32, 2*vad.VADWindowSamples)
	at += 2 * windowDur
	_, err := seg.Push(samples, at)
	if !errors.Is(err, f.errs[1]) {
		t.Errorf("Push error = %v, want the VAD's error: a failed window must never pass as silence or speech", err)
	}
}

// WHY: the M3.4a judge's P2 — the error path returned before trimming the carry, so the
// consumed windows were re-fed on the next Push: duplicated audio, inflated speech time, and a
// sentence that could be emitted twice; with a permanently failing VAD the carry grew without
// bound. An error must drop the backlog: each window processed exactly once, and the failed
// window gone — the VAD's state after a failed compute is uncertain, and losing under one
// window of audio is harmless next to re-feeding.
func TestSegmenterProcessesEachWindowOnceAcrossAnError(t *testing.T) {
	f := &fakeVAD{
		script: append(append(speechWindows(6), speechWindows(5)...), silence(16)...),
		errs:   []error{nil, nil, nil, nil, nil, errors.New("vad failed")},
	}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)
	pushBatch := func(probs ...float32) ([]voice.Segment, error) {
		samples := make([]float32, len(probs)*vad.VADWindowSamples)
		at += time.Duration(len(probs)) * windowDur
		return seg.Push(samples, at)
	}

	// WHY: window 6 fails after five voiced windows; the batch reports the error.
	if _, err := pushBatch(speechWindows(6)...); !errors.Is(err, f.errs[5]) {
		t.Fatalf("first Push error = %v, want the VAD's failure on window 6", err)
	}
	// WHY: the stream recovers: five more voiced windows continue the sentence (the speech
	// state survived the error), then the silence that cuts it.
	if _, err := pushBatch(speechWindows(5)...); err != nil {
		t.Fatalf("second Push = %v, want recovery after the error", err)
	}
	got, err := pushBatch(silence(16)...)
	if err != nil {
		t.Fatalf("third Push = %v", err)
	}
	// WHY: 6 + 5 + 16 windows — every window processed exactly once, the re-feed gone.
	if f.i != 27 {
		t.Errorf("VAD calls = %d, want 27: each window exactly once, even across the error", f.i)
	}
	if len(got) != 1 {
		t.Fatalf("segments = %+v, want the one sentence after the error", got)
	}
	s := got[0]
	if len(s.Samples) != 26*vad.VADWindowSamples {
		t.Errorf("Samples = %d samples, want %d: the failed window is dropped, the others counted once", len(s.Samples), 26*vad.VADWindowSamples)
	}
	if s.Speech != 10*windowDur {
		t.Errorf("Speech = %v, want %v: the ten voiced windows — the error adds no speech time", s.Speech, 10*windowDur)
	}
}

// WHY: the stream ends — an open sentence with enough speech is handed over by Flush, and
// the handover forgets it; a short or absent open sentence hands nothing.
func TestSegmenterFlushHandsTheOpenSentence(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	pushProbs(t, f, seg, &at, speechWindows(10)...)
	got := seg.Flush(at)
	if len(got) != 1 {
		t.Fatalf("Flush = %+v, want the open sentence", got)
	}
	s := got[0]
	if s.TurnEnd || s.Speech != 10*windowDur || s.SpeechStart != 0 || s.SpeechEnd != 10*windowDur || s.EndedAt != at {
		t.Errorf("flushed = %+v, want the open sentence ended at the flush time %v", s, at)
	}
	if again := seg.Flush(at); len(again) != 0 {
		t.Errorf("second Flush = %+v, want nothing: the handover forgets the sentence", again)
	}

	short := &fakeVAD{}
	shortSeg := voice.NewSegmenter(short, segmenterTestConfig())
	shortAt := time.Duration(0)
	pushProbs(t, short, shortSeg, &shortAt, speechWindows(3)...)
	if got := shortSeg.Flush(shortAt); len(got) != 0 {
		t.Errorf("Flush of a 96 ms sentence = %+v, want nothing: below the floor", got)
	}

	idle := &fakeVAD{}
	idleSeg := voice.NewSegmenter(idle, segmenterTestConfig())
	if got := idleSeg.Flush(0); len(got) != 0 {
		t.Errorf("Flush of nothing = %+v, want nothing", got)
	}
}

// WHY: the anchor must be the BUFFER's start (the pre-roll), not the first voiced window and
// not the configured PreRoll cap. A short pre-roll — speech at window 2, so the buffer is 64 ms
// but the cap is 300 ms — makes SamplesStart (0) differ from SpeechStart (64 ms): a Flush that
// used SpeechStart, or that subtracted the cap instead of the actual pre-roll length, would
// misplace every word time. The M3.5a-c bridge judge's folded verification found the Flush
// anchor mutant (using s.start) survived the no-pre-roll flush test, where both give 0.
func TestSegmenterFlushAnchorsAtTheBufferStartNotTheSpeech(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	pushProbs(t, f, seg, &at, append(silence(2), speechWindows(10)...)...)
	got := seg.Flush(at)
	if len(got) != 1 {
		t.Fatalf("Flush = %+v, want the open sentence", got)
	}
	s := got[0]
	if s.SpeechStart != 2*windowDur {
		t.Errorf("SpeechStart = %v, want %v: the first voiced window is window 2", s.SpeechStart, 2*windowDur)
	}
	if s.SamplesStart != 0 {
		t.Errorf("SamplesStart = %v, want 0: the buffer starts at the pre-roll (the stream start), not at the speech and not at the cap", s.SamplesStart)
	}
	if s.SamplesStart == s.SpeechStart {
		t.Errorf("SamplesStart == SpeechStart == %v: with a pre-roll the two must differ, or the pin proves nothing", s.SpeechStart)
	}
}

// WHY: the M3.4b judge's P2 — the Flush order (open sentence, then marker) was unpinned:
// swapping the two blocks kept the package green, though the WHY claimed the order. The
// combination is reachable: a pause cuts the sentence and arms the turn, then the speaker
// resumes — Flush must hand the sentence first and the marker behind it.
func TestSegmenterFlushHandsTheSentenceBeforeTheMarker(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	// WHY: speech, the cutting silence (sentence emitted, turn armed), then resumed speech —
	// the open sentence at flush time.
	if got := pushProbs(t, f, seg, &at, append(speechWindows(10), silence(16)...)...); len(got) != 1 || got[0].TurnEnd {
		t.Fatalf("push = %+v, want the sentence", got)
	}
	pushProbs(t, f, seg, &at, speechWindows(10)...)

	got := seg.Flush(at)
	if len(got) != 2 {
		t.Fatalf("Flush = %+v, want the open sentence and the marker", got)
	}
	sentence, marker := got[0], got[1]
	if sentence.TurnEnd || sentence.Speech != 10*windowDur {
		t.Errorf("first = %+v, want the open sentence with %v of speech", sentence, 10*windowDur)
	}
	if !marker.TurnEnd || len(marker.Samples) != 0 || marker.EndedAt != at {
		t.Errorf("second = %+v, want the marker behind it, ended at the flush time %v", marker, at)
	}
}

// WHY: the M3.4b judge's P3 — with the failure the LAST window of its batch, "drop only the
// failed window" passes the error test: the two decisions differ only when windows follow
// the failure. Drop-the-whole-backlog is the documented decision; this pins it — after the
// error, only the next Push's windows are processed, and the batch's tail is gone.
func TestSegmenterDropsTheWholeBacklogOnAMidBatchError(t *testing.T) {
	f := &fakeVAD{
		script: []float32{0.9, 0.9, 0.9, 0.1},
		errs:   []error{nil, nil, errors.New("vad failed")},
	}
	seg := voice.NewSegmenter(f, segmenterTestConfig())

	// WHY: window 3 fails after two voiced windows; window 4 is in the batch after it.
	samples := make([]float32, 4*vad.VADWindowSamples)
	if _, err := seg.Push(samples, 4*windowDur); !errors.Is(err, f.errs[2]) {
		t.Fatalf("Push error = %v, want the failure on window 3", err)
	}
	// WHY: the next Push carries one silence window — the drop-whole-backlog decision
	// processes exactly it; drop-only-the-failed would also re-feed window 4.
	if _, err := seg.Push(make([]float32, vad.VADWindowSamples), 5*windowDur); err != nil {
		t.Fatalf("second Push = %v", err)
	}
	if f.i != 4 {
		t.Errorf("VAD calls = %d, want 4: the windows after the failed one are dropped with the backlog, not re-fed", f.i)
	}
}

// WHY: the M3.4a judge's P3 — a stream ending between a cut sentence and its TurnSilence ended
// without the marker, so the conductor never learned the turn was over. Stream end is turn end:
// Flush hands the armed marker, behind any open sentence.
func TestSegmenterFlushEndsAnArmedTurn(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	// WHY: the sentence cuts and is emitted by Push (the turn is armed); the stream ends
	// before the TurnSilence fires — the flush must still deliver the marker.
	if got := pushProbs(t, f, seg, &at, append(speechWindows(10), silence(16)...)...); len(got) != 1 || got[0].TurnEnd {
		t.Fatalf("push = %+v, want the sentence", got)
	}
	markers := seg.Flush(at)
	if len(markers) != 1 || !markers[0].TurnEnd {
		t.Fatalf("Flush = %+v, want the turn-end marker", markers)
	}
	if markers[0].SpeechEnd != 10*windowDur || markers[0].EndedAt != at || len(markers[0].Samples) != 0 {
		t.Errorf("marker = %+v, want SpeechEnd %v, EndedAt %v and no samples", markers[0], 10*windowDur, at)
	}
}

// WHY: the turn-end marker is armed by a cut sentence only — pure silence, however long,
// never ends a turn that never started.
func TestSegmenterSilenceAloneNeverEndsATurn(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	if got := pushProbs(t, f, seg, &at, silence(60)...); len(got) != 0 {
		t.Errorf("segments = %+v, want none: 1920 ms of silence without a cut sentence arms nothing", got)
	}
}

// WHY: the marker stays behind the sentence that armed it. The TurnSilence clamp itself is
// defensive normalization — after an EndSilence cut the turn check already implies a gap of at
// least EndSilence, so the M3.4a judge found removing the clamp changes no observable behavior;
// what this test pins is the ordering and the marker's shape.
func TestSegmenterKeepsTheMarkerBehindTheSentence(t *testing.T) {
	f := &fakeVAD{}
	cfg := segmenterTestConfig()
	cfg.TurnSilence = 0
	seg := voice.NewSegmenter(f, cfg)
	at := time.Duration(0)

	// WHY: the clamped 500 ms is already past since the last voiced window (320 ms) when the
	// sentence cuts at window 25 (end 832 ms) — the marker fires in the same batch, behind
	// the sentence.
	got := pushProbs(t, f, seg, &at, append(speechWindows(10), silence(16)...)...)
	if len(got) != 2 {
		t.Fatalf("segments = %+v, want the sentence and the clamped turn-end", got)
	}
	if got[0].TurnEnd || got[0].Speech != 10*windowDur {
		t.Errorf("first segment = %+v, want the sentence first", got[0])
	}
	if !got[1].TurnEnd || got[1].EndedAt != 26*windowDur || len(got[1].Samples) != 0 {
		t.Errorf("second segment = %+v, want the turn-end marker at %v with no samples", got[1], 26*windowDur)
	}
}
