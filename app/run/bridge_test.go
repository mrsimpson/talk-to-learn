package run

// WHY: the bridge translates the voice pipeline's events into the conductor's input queue
// (the pump): sentence transcripts buffer until the turn-end marker — one InputTurnEnd per
// turn, the segmenter's two-level silence design made for it — and a turn with no sentence
// that made it evaporates. The turn-end marker is the ONLY thing that delivers a buffered
// sentence: the endpointing rules own turn boundaries, so a sentence the rules never cut is not
// a completed turn, and an undelivered buffer at stream-end or give-up is dropped. Errors are
// logged; consecutive failures with no event between them give up (the pump closes, the
// conductor exits cleanly) — a permanently dead microphone must not hot-loop or log-spam. These
// tests drive the bridge with a scripted events source and a real pump, so the translation is
// pinned without a pipeline, a mic or a model.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

type fakeEvents struct {
	// WHY: the steps are a union — voice.Event, error or func — so a test scripts one interleaved
	// sequence of results, exactly as the pipeline yields them; a func step runs when pulled and
	// yields nothing (the test flips the gate mid-stream).
	steps []any
	i     int
}

func (f *fakeEvents) Next(_ context.Context) (voice.Event, error) {
	for f.i < len(f.steps) {
		switch s := f.steps[f.i].(type) {
		case error:
			f.i++
			return voice.Event{}, s
		case voice.Event:
			f.i++
			return s, nil
		case func():
			f.i++
			s()
		default:
			panic("fakeEvents: step is neither an event, an error nor a func")
		}
	}
	return voice.Event{}, io.EOF
}

func transcriptEvent(text string) voice.Event {
	return voice.Event{Kind: voice.EventTranscript, Transcript: voice.Transcript{Text: text}}
}

func turnEndEvent() voice.Event {
	return voice.Event{Kind: voice.EventTurnEnd}
}

// WHY: the bridge logs through the injected func, so the tests see what the learner's terminal
// would — and the give-up rule is only real if the log says so.
func captureLog() (func(string, ...any), *[]string) {
	var lines []string
	return func(format string, args ...any) {
		lines = append(lines, strings.TrimSpace(fmt.Sprintf(format, args...)))
	}, &lines
}

// WHY: run() has returned, so every input the bridge will ever push is already queued; the
// drain reads until the pump goes quiet (a short per-call deadline — an open, empty pump blocks)
// or closes (io.EOF). It must NOT close the pump first: Close discards the queue.
func drainPump(t *testing.T, pump *tui.Pump) []session.Input {
	t.Helper()
	var out []session.Input
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		in, err := pump.Next(ctx)
		cancel()
		if err != nil {
			return out
		}
		out = append(out, in)
	}
}

func TestVoiceBridgeBuffersSentencesUntilTheTurn(t *testing.T) {
	events := &fakeEvents{steps: []any{
		transcriptEvent("Ich möchte"),
		transcriptEvent("ein Brot kaufen."),
		turnEndEvent(),
	}}
	pump := tui.NewPump()
	logf, lines := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{})}
	b.run(context.Background())

	got := drainPump(t, pump)
	if len(got) != 1 {
		t.Fatalf("inputs = %+v, want exactly one turn-end", got)
	}
	if got[0].Kind != session.InputTurnEnd {
		t.Errorf("input Kind = %q, want %q", got[0].Kind, session.InputTurnEnd)
	}
	if got[0].Text != "Ich möchte ein Brot kaufen." {
		t.Errorf("input Text = %q, want the sentences joined with one space", got[0].Text)
	}
	for _, line := range *lines {
		if strings.Contains(line, "giving up") {
			t.Errorf("log = %q, want no give-up for a clean stream", line)
		}
	}
}

func TestVoiceBridgeResetsTheBufferBetweenTurns(t *testing.T) {
	// WHY: the buffer must reset after each delivered turn — a missing reset glues turn N's
	// text onto turn N+1, repeating every earlier sentence in each later turn. The M3.5a-c
	// bridge judge deleted the Reset and all six tests still passed: every test had at most
	// one turn-end that delivers text.
	events := &fakeEvents{steps: []any{
		transcriptEvent("Eins."),
		turnEndEvent(),
		transcriptEvent("Zwei."),
		turnEndEvent(),
	}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{})}
	b.run(context.Background())

	got := drainPump(t, pump)
	if len(got) != 2 {
		t.Fatalf("inputs = %+v, want two turn-ends", got)
	}
	if got[0].Text != "Eins." || got[1].Text != "Zwei." {
		t.Errorf("inputs = %q and %q, want %q and %q: the buffer resets between turns", got[0].Text, got[1].Text, "Eins.", "Zwei.")
	}
}

func TestVoiceBridgeTurnEvaporatesWhenNoSentenceMadeIt(t *testing.T) {
	events := &fakeEvents{steps: []any{turnEndEvent()}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{})}
	b.run(context.Background())

	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: a turn with no sentence that made it evaporates", got)
	}
}

func TestVoiceBridgeGivesUpAfterConsecutiveErrors(t *testing.T) {
	boom := errors.New("mic gone")
	events := &fakeEvents{steps: []any{boom, boom, boom}}
	pump := tui.NewPump()
	logf, lines := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{})}
	b.run(context.Background())

	// WHY: the give-up's whole point is that the conductor's Run returns — the pump closes, and
	// a closed pump ends the stream with io.EOF at once. A quiet-but-open pump would time out
	// instead, so this distinguishes "closed" from "merely silent".
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := pump.Next(ctx); !errors.Is(err, io.EOF) {
		t.Errorf("pump.Next after the give-up = %v, want io.EOF: the give-up must close the pump", err)
	}
	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none after the give-up", got)
	}
	var errs, gaveUp int
	for _, line := range *lines {
		if strings.Contains(line, "mic gone") {
			errs++
		}
		if strings.Contains(line, "giving up") {
			gaveUp++
		}
	}
	if errs != 3 {
		t.Errorf("error log lines = %d, want 3: every failure is visible", errs)
	}
	if gaveUp != 1 {
		t.Errorf("give-up log lines = %d, want 1: the rule is only real if the log says so", gaveUp)
	}
}

func TestVoiceBridgeErrorCounterResetsOnEvents(t *testing.T) {
	// WHY: two failures, then an event, then two more — the counter resets, so there is no
	// give-up: a glitchy microphone that still delivers keeps the session alive.
	boom := errors.New("glitch")
	events := &fakeEvents{steps: []any{
		boom, boom,
		transcriptEvent("Ein Satz"),
		boom, boom,
	}}
	pump := tui.NewPump()
	logf, lines := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{})}
	b.run(context.Background())

	for _, line := range *lines {
		if strings.Contains(line, "giving up") {
			t.Errorf("log = %q, want no give-up: the event reset the counter", line)
		}
	}
	// WHY: the buffered sentence never met a turn-end marker, and the marker is the only thing
	// that delivers — so at stream-end it is dropped, not queued.
	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: an uncut sentence is not a completed turn", got)
	}
}

func TestVoiceBridgeGiveUpDropsTheBuffer(t *testing.T) {
	// WHY: a give-up is the session dying — the pump closes and its queue is discarded, so the
	// buffered sentence cannot be delivered anyway; dropping it is the honest outcome, and the
	// log says why the session ends.
	boom := errors.New("mic gone")
	events := &fakeEvents{steps: []any{transcriptEvent("Ein Satz"), boom, boom, boom}}
	pump := tui.NewPump()
	logf, lines := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{})}
	b.run(context.Background())

	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: the give-up drops the buffer", got)
	}
	var gaveUp int
	for _, line := range *lines {
		if strings.Contains(line, "giving up") {
			gaveUp++
		}
	}
	if gaveUp != 1 {
		t.Errorf("give-up log lines = %d, want 1", gaveUp)
	}
}

func TestVoiceBridgeStopsOnCancelledContext(t *testing.T) {
	events := &fakeEvents{steps: []any{transcriptEvent("Ein Satz"), turnEndEvent()}}
	pump := tui.NewPump()
	logf, lines := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{})}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b.run(ctx)

	if len(*lines) != 0 {
		t.Errorf("log = %q, want silence for a cancelled run", *lines)
	}
	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: a cancelled run queues nothing", got)
	}
}

// WHY: a deterministic clock for the gate's tail — the test moves time, the gate reads it.
type fakeGateClock struct{ now time.Time }

func (c *fakeGateClock) Now() time.Time { return c.now }

// WHY: the half-duplex gate (live run 10) — the tutor hears itself: its own words come back as
// learner turns and the conversation drives itself, never waiting for the learner. The bridge's
// side of the gate: while it is active the transcripts are the echo and never reach the
// conductor.
func TestVoiceBridgeDropsTheEchoWhileTheGateIsActive(t *testing.T) {
	events := &fakeEvents{steps: []any{
		transcriptEvent("Ich möchte einen Kaffee, bitte."),
		turnEndEvent(),
	}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	gate := newSpeechGate(realClock{})
	gate.begin()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: gate}
	b.run(context.Background())

	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: the tutor's echo never becomes a learner turn", got)
	}
}

// WHY: the recorded barge-in decision — a transcript that arrived while the tutor's LLM call was
// in flight (before the gate opened) is queued and processed after the answer. Its turn-end can
// land while the gate is active; the buffer predates the gate and must survive it.
func TestVoiceBridgeKeepsABargeInBufferedBeforeTheGate(t *testing.T) {
	gate := newSpeechGate(realClock{})
	events := &fakeEvents{steps: []any{
		transcriptEvent("Und einen Kaffee."),
		func() { gate.begin() },
		turnEndEvent(),
	}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: gate}
	b.run(context.Background())

	got := drainPump(t, pump)
	if len(got) != 1 || got[0].Text != "Und einen Kaffee." {
		t.Errorf("inputs = %+v, want the pre-gate barge-in delivered", got)
	}
}

// WHY: the tail is whisper's lag, not a lockout — after it the microphone is free again and the
// learner's speech reaches the conductor.
func TestVoiceBridgeOpensTheMicrophoneAfterTheTail(t *testing.T) {
	clock := &fakeGateClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	gate := newSpeechGate(clock)
	gate.begin()
	gate.end(1500 * time.Millisecond)
	events := &fakeEvents{steps: []any{
		transcriptEvent("Noch eins."),
		func() { clock.now = clock.now.Add(2 * time.Second) },
		transcriptEvent("Und bitte."),
		turnEndEvent(),
	}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: gate}
	b.run(context.Background())

	got := drainPump(t, pump)
	if len(got) != 1 || got[0].Text != "Und bitte." {
		t.Errorf("inputs = %+v, want only the post-tail transcript", got)
	}
}

// WHY: the microphone mute (live run 10) — 'm' disables the mic and the bridge drops every
// transcript while it is on, so the tutor stops listening; the voice output is untouched.
func TestMicMuteToggle(t *testing.T) {
	m := &micMute{}
	if m.IsMuted() {
		t.Error("a fresh mute reports muted, want unmuted")
	}
	if on := m.Toggle(); !on {
		t.Error("Toggle = false, want the mute on")
	}
	if !m.IsMuted() {
		t.Error("IsMuted = false after Toggle, want true")
	}
	if on := m.Toggle(); on {
		t.Error("Toggle = true, want the mute off")
	}
}

func TestVoiceBridgeDropsTranscriptsWhileMuted(t *testing.T) {
	mute := &micMute{}
	mute.Toggle()
	events := &fakeEvents{steps: []any{
		transcriptEvent("Hallo"),
		turnEndEvent(),
	}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{}), mute: mute}
	b.run(context.Background())

	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: the mic is muted, the tutor listens to nothing", got)
	}
}

func TestVoiceBridgeDeliversAgainAfterUnmute(t *testing.T) {
	mute := &micMute{}
	mute.Toggle()
	events := &fakeEvents{steps: []any{
		transcriptEvent("Hallo"),
		func() { mute.Toggle() },
		transcriptEvent("Tschüss"),
		turnEndEvent(),
	}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf, gate: newSpeechGate(realClock{}), mute: mute}
	b.run(context.Background())

	got := drainPump(t, pump)
	if len(got) != 1 || got[0].Text != "Tschüss" {
		t.Errorf("inputs = %+v, want only the post-unmute transcript", got)
	}
}
