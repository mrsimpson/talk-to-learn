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
)

// WHY: the window the tests speak in — 512 samples at 16 kHz, 32 ms; every expected timestamp
// below is a count of these.
var windowDur = time.Duration(voice.VADWindowSamples) * time.Second / voice.SampleRate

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
	samples := make([]float32, len(probs)*voice.VADWindowSamples)
	*at += time.Duration(len(probs)) * windowDur
	got, err := seg.Push(samples, *at)
	if err != nil {
		t.Fatalf("Push(%d windows) = %v", len(probs), err)
	}
	return got
}

func speech(n int) []float32 {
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
	probs := append(silence(4), append(speech(10), silence(16)...)...)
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
	if s.SpeechEnd != 14*windowDur {
		t.Errorf("SpeechEnd = %v, want %v: the end of the last voiced window", s.SpeechEnd, 14*windowDur)
	}
	if s.EndedAt != 30*windowDur {
		t.Errorf("EndedAt = %v, want %v: the end of the window where the silence rule fired", s.EndedAt, 30*windowDur)
	}
	if s.Speech != 10*windowDur {
		t.Errorf("Speech = %v, want %v: the voiced windows only", s.Speech, 10*windowDur)
	}
	if len(s.Samples) != 30*voice.VADWindowSamples {
		t.Errorf("Samples = %d samples, want %d: the pre-roll plus every window up to the cut", len(s.Samples), 30*voice.VADWindowSamples)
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
	got := pushProbs(t, f, seg, &at, append(speech(10), silence(20)...)...)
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

	if got := pushProbs(t, f, seg, &at, append(speech(3), silence(16)...)...); len(got) != 0 {
		t.Errorf("segments = %+v, want none: 96 ms of speech is below the 250 ms floor", got)
	}
	if f.resets != 1 {
		t.Errorf("VAD resets = %d, want 1: the cut happened, the state must not leak", f.resets)
	}
	if got := pushProbs(t, f, seg, &at, silence(10)...); len(got) != 0 {
		t.Errorf("segments after the drop = %+v, want none: a dropped sentence does not arm the turn-end", got)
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

	got := pushProbs(t, f, seg, &at, speech(20)...)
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
	if got := push(voice.VADWindowSamples); len(got) != 0 || f.i != 2 {
		t.Errorf("push(512) = %+v with %d windows processed, want the second window", got, f.i)
	}
}

// WHY: a failed window is visible and stops the batch — the pump logs and moves on instead of
// cutting on a guess.
func TestSegmenterErrorsTravel(t *testing.T) {
	f := &fakeVAD{script: []float32{0.9}, errs: []error{nil, errors.New("vad failed")}}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	f.script = append(f.script, 0.9)
	samples := make([]float32, 2*voice.VADWindowSamples)
	at += 2 * windowDur
	_, err := seg.Push(samples, at)
	if !errors.Is(err, f.errs[1]) {
		t.Errorf("Push error = %v, want the VAD's error: a failed window must never pass as silence or speech", err)
	}
}

// WHY: the stream ends — an open sentence with enough speech is handed over by Flush, and
// the handover forgets it; a short or absent open sentence hands nothing.
func TestSegmenterFlushHandsTheOpenSentence(t *testing.T) {
	f := &fakeVAD{}
	seg := voice.NewSegmenter(f, segmenterTestConfig())
	at := time.Duration(0)

	pushProbs(t, f, seg, &at, speech(10)...)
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
	pushProbs(t, short, shortSeg, &shortAt, speech(3)...)
	if got := shortSeg.Flush(shortAt); len(got) != 0 {
		t.Errorf("Flush of a 96 ms sentence = %+v, want nothing: below the floor", got)
	}

	idle := &fakeVAD{}
	idleSeg := voice.NewSegmenter(idle, segmenterTestConfig())
	if got := idleSeg.Flush(0); len(got) != 0 {
		t.Errorf("Flush of nothing = %+v, want nothing", got)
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

// WHY: a TurnSilence below EndSilence is a misconfiguration; the segmenter clamps it (the
// agentic-office rule) so a turn can never end before a sentence could, and the marker stays
// behind the sentence it follows.
func TestSegmenterClampsTurnSilenceToAtLeastEndSilence(t *testing.T) {
	f := &fakeVAD{}
	cfg := segmenterTestConfig()
	cfg.TurnSilence = 0
	seg := voice.NewSegmenter(f, cfg)
	at := time.Duration(0)

	// WHY: the clamped 500 ms is already past since the last voiced window (320 ms) when the
	// sentence cuts at window 25 (end 832 ms) — the marker fires in the same batch, behind
	// the sentence.
	got := pushProbs(t, f, seg, &at, append(speech(10), silence(16)...)...)
	if len(got) != 2 {
		t.Fatalf("segments = %+v, want the sentence and the clamped turn-end", got)
	}
	if !got[0].TurnEnd || got[0].Speech != 10*windowDur {
		t.Errorf("first segment = %+v, want the sentence first", got[0])
	}
	if !got[1].TurnEnd || got[1].EndedAt != 26*windowDur || len(got[1].Samples) != 0 {
		t.Errorf("second segment = %+v, want the turn-end marker at %v with no samples", got[1], 26*windowDur)
	}
}
