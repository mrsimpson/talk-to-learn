package voice_test

// WHY: the voice block's output side — the Speaker composes the sentence splitter with the TTS
// and playback ports so a tutor utterance starts playing with its first sentence (ADR 0003). The
// ports are faked here: the pipeline, the language passthrough, the cancellation and the error
// paths are pinned without an engine, a sound card or a model (design.md).

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session/speech"
	"github.com/mrsimpson/talk-to-learn/app/voice"
	"github.com/mrsimpson/talk-to-learn/app/voice/tts"
)

// WHY: ONE ordered event log both fakes append to — the pins compare positions within it.
type eventLog struct {
	mu     sync.Mutex
	events []string
}

func (l *eventLog) add(e string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, e)
}

func (l *eventLog) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.events...)
}

func indexOf(events []string, prefix string) int {
	for i, e := range events {
		if strings.HasPrefix(e, prefix) {
			return i
		}
	}
	return -1
}

func awaitEvent(t *testing.T, log *eventLog, event string, limit time.Duration) {
	t.Helper()
	deadline := time.After(limit)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		for _, e := range log.list() {
			if e == event {
				return
			}
		}
		select {
		case <-deadline:
			t.Fatalf("the event %q never appeared within %s; events so far: %q", event, limit, log.list())
		case <-ticker.C:
		}
	}
}

// WHY: the TTS fake answers every synthesis with a deterministic byte string; a gate holds one
// sentence's synthesis so the test can watch playback start while it is still held. The fake
// honors cancellation like a real engine — a cancelled run surfaces the context error.
type fakeTTS struct {
	log   *eventLog
	wav   []byte
	err   error
	gates map[string]chan struct{}
}

func (f *fakeTTS) Synthesize(ctx context.Context, cmd tts.SynthesizeCommand) ([]byte, error) {
	f.log.add("synthesize:" + cmd.Text + "|" + cmd.Language)
	if gate, ok := f.gates[cmd.Text]; ok {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.wav, nil
}

// WHY: the playback fake records what it was told to play; a release channel holds playback and
// a playErr fails it.
type fakePlayback struct {
	log     *eventLog
	release chan struct{}
	playErr error
}

func (f *fakePlayback) Play(ctx context.Context, audio []byte) error {
	f.log.add("play:" + string(audio))
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.playErr
}

const threeSentences = "Fast richtig. Ich gehe nach Hause. Wir sehen uns."

// WHY: the pipeline pin — with the second sentence's synthesis held, the first sentence still
// reaches playback. A sequential "synthesize everything, then play" implementation blocks on the
// held synthesis and never plays; the pipeline (ADR 0003) synthesizes ahead of playback and
// passes. The exact order of a synthesis and the playback it precedes is not pinned — those two
// events race by design — but every sentence is synthesized before IT is played, the syntheses
// keep their order, and the playbacks keep theirs.
func TestSpeakerPlaysTheFirstSentenceWhileTheRestIsSynthesized(t *testing.T) {
	log := &eventLog{}
	held := make(chan struct{})
	tts := &fakeTTS{log: log, wav: []byte("wav"), gates: map[string]chan struct{}{
		"Ich gehe nach Hause.": held,
	}}
	player := &fakePlayback{log: log}
	speaker := voice.NewSpeaker(tts, player)

	done := make(chan error, 1)
	go func() {
		done <- speaker.Speak(context.Background(), speech.SpeakCommand{Text: threeSentences, Language: "de"})
	}()

	awaitEvent(t, log, "play:wav", 2*time.Second)
	close(held)
	if err := <-done; err != nil {
		t.Fatalf("Speak = %v, want nil", err)
	}

	events := log.list()
	iS1 := indexOf(events, "synthesize:Fast richtig.")
	iS2 := indexOf(events, "synthesize:Ich gehe nach Hause.")
	iS3 := indexOf(events, "synthesize:Wir sehen uns.")
	if iS1 < 0 || iS2 < 0 || iS3 < 0 {
		t.Fatalf("not every sentence was synthesized: %q", events)
	}
	if !(iS1 < iS2 && iS2 < iS3) {
		t.Errorf("synthesis order = %q, want the sentences in order", events)
	}
	var plays []int
	for i, e := range events {
		if e == "play:wav" {
			plays = append(plays, i)
		}
	}
	if len(plays) != 3 {
		t.Fatalf("plays = %d, want 3: %q", len(plays), events)
	}
	if !(iS1 < plays[0] && iS2 < plays[1] && iS3 < plays[2]) {
		t.Errorf("a sentence was played before it was synthesized: %q", events)
	}
	for _, e := range events {
		if strings.HasPrefix(e, "synthesize:") && !strings.HasSuffix(e, "|de") {
			t.Errorf("synthesis event %q lost the language: every sentence carries the command's language", e)
		}
	}
}

// WHY: empty speaks nothing — the conductor may hand the speaker text without words, and no
// engine must be touched for it.
func TestSpeakerSpeaksNothingForEmptyText(t *testing.T) {
	log := &eventLog{}
	speaker := voice.NewSpeaker(&fakeTTS{log: log, wav: []byte("wav")}, &fakePlayback{log: log})
	if err := speaker.Speak(context.Background(), speech.SpeakCommand{Text: "   "}); err != nil {
		t.Fatalf("Speak = %v, want nil", err)
	}
	if events := log.list(); len(events) != 0 {
		t.Errorf("events = %q, want none: empty text speaks nothing", events)
	}
}

// WHY: cancellation stops the speaker — a cancelled run must surface the context error, never a
// half-played utterance or a hung synthesis.
func TestSpeakerStopsOnCancellation(t *testing.T) {
	log := &eventLog{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	speaker := voice.NewSpeaker(&fakeTTS{log: log, wav: []byte("wav")}, &fakePlayback{log: log})

	err := speaker.Speak(ctx, speech.SpeakCommand{Text: threeSentences, Language: "de"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Speak = %v, want the context error: a cancelled run stops the speaker", err)
	}
}

// WHY: a synthesis failure ends the utterance visibly — the conductor reports it and nothing
// keeps playing.
func TestSpeakerStopsOnSynthesisError(t *testing.T) {
	log := &eventLog{}
	boom := errors.New("engine died")
	speaker := voice.NewSpeaker(&fakeTTS{log: log, err: boom}, &fakePlayback{log: log})

	err := speaker.Speak(context.Background(), speech.SpeakCommand{Text: threeSentences, Language: "de"})
	if !errors.Is(err, boom) {
		t.Errorf("Speak = %v, want the synthesis error: a failed sentence ends the utterance", err)
	}
}

// WHY: a playback failure ends the utterance visibly too — the run does not continue with a
// silent tutor and a dead sound path.
func TestSpeakerStopsOnPlaybackError(t *testing.T) {
	log := &eventLog{}
	boom := errors.New("no sound card")
	speaker := voice.NewSpeaker(&fakeTTS{log: log, wav: []byte("wav")}, &fakePlayback{log: log, playErr: boom})

	err := speaker.Speak(context.Background(), speech.SpeakCommand{Text: threeSentences, Language: "de"})
	if !errors.Is(err, boom) {
		t.Errorf("Speak = %v, want the playback error: a failed utterance ends visibly", err)
	}
}
