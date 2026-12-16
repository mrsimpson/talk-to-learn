package tui_test

// WHY: the pump is the interactive shell's InputSource (app/session/input.go): the typed/voice
// side and the key side push into ONE queue and the conductor pulls from it, so a command wakes
// the conductor while the learner is silent. Channels are an internal detail of the adapter — the
// port contract stays channel-free (ADR 0001 §6).

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: the compile pin — the conductor only ever sees the port; a missing or misnamed method
// fails here, not somewhere in the wiring.
var _ session.InputSource = (*tui.Pump)(nil)

var (
	inputHallo    = session.Input{Kind: session.InputTurnEnd, Text: "hallo"}
	inputWieder   = session.Input{Kind: session.InputTurnEnd, Text: "wieder"}
	commandRepeat = session.Input{Kind: session.InputCommand, Command: session.CommandRepeatTarget}
)

type nextResult struct {
	in  session.Input
	err error
}

// WHY: on its own goroutine with a buffered result channel, so a test can watch Next really
// blocking instead of hanging with it — the watchdog turns a hang into a failure.
func startNext(p *tui.Pump, ctx context.Context) <-chan nextResult {
	done := make(chan nextResult, 1)
	go func() {
		in, err := p.Next(ctx)
		done <- nextResult{in: in, err: err}
	}()
	return done
}

func awaitNext(t *testing.T, done <-chan nextResult) nextResult {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("Next did not return: the pump hangs")
		return nextResult{}
	}
}

func TestPumpDeliversPushedInputsInOrder(t *testing.T) {
	p := tui.NewPump()
	p.Push(inputHallo)
	p.Push(commandRepeat)
	p.Push(inputWieder)

	for _, want := range []session.Input{inputHallo, commandRepeat, inputWieder} {
		got := awaitNext(t, startNext(p, context.Background()))
		if got.err != nil {
			t.Fatalf("Next = %v, want %+v", got.err, want)
		}
		if got.in != want {
			t.Errorf("Next = %+v, want %+v: inputs arrive in push order", got.in, want)
		}
	}
}

// WHY: pushed from ANOTHER goroutine while Next is blocked — this is the pump's thread-safety
// story: the queue is lock-protected, Push is safe from any goroutine, and a push wakes Next.
func TestPumpNextBlocksUntilAnInputIsPushed(t *testing.T) {
	p := tui.NewPump()
	done := startNext(p, context.Background())
	select {
	case r := <-done:
		t.Fatalf("Next returned (%+v, %v) from an empty pump: it must block until a push or Close", r.in, r.err)
	case <-time.After(100 * time.Millisecond):
	}

	go func() { p.Push(inputHallo) }()
	got := awaitNext(t, done)
	if got.err != nil || got.in != inputHallo {
		t.Errorf("Next after the push = (%+v, %v), want (%+v, nil)", got.in, got.err, inputHallo)
	}
}

func TestPumpNextReturnsTheContextErrorOnCancel(t *testing.T) {
	p := tui.NewPump()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startNext(p, ctx)

	cancel()
	got := awaitNext(t, done)
	if !errors.Is(got.err, context.Canceled) {
		t.Errorf("Next = %v, want the context error: Ctrl-C must surface as the ctx error, not as EOF", got.err)
	}
}

// WHY: pinned — Close is the end of the stream: Close is idempotent, the queue is dropped (an
// input of a dead shell must not resurface in the conductor), and Push after Close is ignored.
func TestPumpCloseEndsTheStream(t *testing.T) {
	p := tui.NewPump()
	p.Push(inputHallo)
	p.Close()

	got := awaitNext(t, startNext(p, context.Background()))
	if !errors.Is(got.err, io.EOF) {
		t.Errorf("Next after Close = (%+v, %v), want io.EOF", got.in, got.err)
	}
	p.Close()
	p.Push(inputWieder)
	got = awaitNext(t, startNext(p, context.Background()))
	if !errors.Is(got.err, io.EOF) {
		t.Errorf("Next after a second Close and a push = (%+v, %v), want io.EOF", got.in, got.err)
	}
}

func TestPumpCloseWakesABlockedNext(t *testing.T) {
	p := tui.NewPump()
	done := startNext(p, context.Background())
	select {
	case r := <-done:
		t.Fatalf("Next returned (%+v, %v) from an empty pump: it must block until a push or Close", r.in, r.err)
	case <-time.After(100 * time.Millisecond):
	}
	p.Close()
	got := awaitNext(t, done)
	if !errors.Is(got.err, io.EOF) {
		t.Errorf("Next after Close = (%+v, %v), want io.EOF", got.in, got.err)
	}
}

func TestPumpDrainTakesTurnEndsOutOldestFirstAndKeepsCommands(t *testing.T) {
	p := tui.NewPump()
	p.Push(inputHallo)
	p.Push(commandRepeat)
	p.Push(inputWieder)

	got := p.DrainTurnEnds()
	want := []session.Input{inputHallo, inputWieder}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DrainTurnEnds = %+v, want %+v: turn-ends come out oldest first, commands stay queued in order", got, want)
	}

	cmd := awaitNext(t, startNext(p, context.Background()))
	if cmd.err != nil || cmd.in != commandRepeat {
		t.Errorf("Next after the drain = (%+v, %v), want (%+v, nil)", cmd.in, cmd.err, commandRepeat)
	}
	if rest := p.DrainTurnEnds(); rest != nil {
		t.Errorf("second drain = %+v, want nil: a drained turn-end must never come back through Next or a drain", rest)
	}
}

// WHY: pinned — a drain without turn-ends returns nil, matching the fakes in app/session.
func TestPumpDrainOnAQueueWithoutTurnEndsReturnsNil(t *testing.T) {
	p := tui.NewPump()
	if got := p.DrainTurnEnds(); got != nil {
		t.Errorf("DrainTurnEnds on a fresh pump = %+v, want nil", got)
	}
	p.Push(commandRepeat)
	if got := p.DrainTurnEnds(); got != nil {
		t.Errorf("DrainTurnEnds on a commands-only queue = %+v, want nil: commands stay queued", got)
	}
}
