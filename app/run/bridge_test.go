package run

// WHY: the bridge translates the voice pipeline's events into the conductor's input queue
// (the pump): sentence transcripts buffer until the turn-end marker — one InputTurnEnd per
// turn, the segmenter's two-level silence design made for it — and a turn with no sentence
// that made it evaporates. Errors are logged; consecutive failures with no event between
// them give up (the pump closes, the conductor exits cleanly) — a permanently dead microphone
// must not hot-loop or log-spam. These tests drive the bridge with a scripted events source
// and a real pump, so the translation is pinned without a pipeline, a mic or a model.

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
	// WHY: the steps are a union — voice.Event or error — so a test scripts one
	// interleaved sequence of results, exactly as the pipeline yields them.
	steps []any
	i     int
}

func (f *fakeEvents) Next(_ context.Context) (voice.Event, error) {
	if f.i >= len(f.steps) {
		return voice.Event{}, io.EOF
	}
	switch s := f.steps[f.i].(type) {
	case error:
		f.i++
		return voice.Event{}, s
	case voice.Event:
		f.i++
		return s, nil
	default:
		panic("fakeEvents: step is neither an event nor an error")
	}
}

func transcriptEvent(text string) voice.Event {
	return voice.Event{Kind: voice.EventTranscript, Transcript: voice.Transcript{Text: text}}
}

func turnEndEvent() voice.Event {
	return voice.Event{Kind: voice.EventTurnEnd}
}

// WHY: the bridge logs through the injected func, so the tests see what the learner's
// terminal would — and the give-up rule is only real if the log says so.
func captureLog() (func(string, ...any), *[]string) {
	var lines []string
	return func(format string, args ...any) {
		lines = append(lines, strings.TrimSpace(fmt.Sprintf(format, args...)))
	}, &lines
}

func drainPump(t *testing.T, pump *tui.Pump) []session.Input {
	t.Helper()
	var out []session.Input
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for {
		in, err := pump.Next(ctx)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("pump.Next = %v", err)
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
	b := &voiceBridge{pump: pump, events: events, logf: logf}
	b.run(context.Background())
	pump.Close()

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

func TestVoiceBridgeTurnEvaporatesWhenNoSentenceMadeIt(t *testing.T) {
	events := &fakeEvents{steps: []any{turnEndEvent()}}
	pump := tui.NewPump()
	logf, _ := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf}
	b.run(context.Background())
	pump.Close()

	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: a turn with no sentence that made it evaporates", got)
	}
}

func TestVoiceBridgeGivesUpAfterConsecutiveErrors(t *testing.T) {
	boom := errors.New("mic gone")
	events := &fakeEvents{steps: []any{boom, boom, boom}}
	pump := tui.NewPump()
	logf, lines := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf}
	b.run(context.Background())

	// WHY: the bridge closed the pump itself — the conductor's Next sees the clean end, and
	// the log tells the learner's terminal why.
	got := drainPump(t, pump)
	if len(got) != 0 {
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
	b := &voiceBridge{pump: pump, events: events, logf: logf}
	b.run(context.Background())
	pump.Close()

	for _, line := range *lines {
		if strings.Contains(line, "giving up") {
			t.Errorf("log = %q, want no give-up: the event reset the counter", line)
		}
	}
	// WHY: the buffered sentence never met a turn-end, so nothing is queued.
	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none", got)
	}
}

func TestVoiceBridgeStopsOnCancelledContext(t *testing.T) {
	events := &fakeEvents{steps: []any{transcriptEvent("Ein Satz"), turnEndEvent()}}
	pump := tui.NewPump()
	logf, lines := captureLog()
	b := &voiceBridge{pump: pump, events: events, logf: logf}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b.run(ctx)

	if len(*lines) != 0 {
		t.Errorf("log = %q, want silence for a cancelled run", *lines)
	}
	pump.Close()
	if got := drainPump(t, pump); len(got) != 0 {
		t.Errorf("inputs = %+v, want none: a cancelled run queues nothing", got)
	}
}
