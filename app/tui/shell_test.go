package tui_test

// WHY: the shell core is the brain the Bubble Tea model will delegate to, and it is
// goroutine-free on purpose: every entry point (Publish, KeyPress, Type, Submit, View) is called
// from the single UI goroutine the wiring chooses, so the core needs no lock — the conductor's
// synchronous Publish calls are marshalled into that goroutine by the wiring, never by the core.
// Only the pump crosses goroutines, and it owns its locking (see pump_test.go).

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

// WHY: the compile pin — the conductor calls the shell as its Listener; a missing or misnamed
// method fails here.
var _ session.Listener = (*tui.Shell)(nil)

// WHY: the production sink pushes commands into the pump — the same queue the conductor pulls
// from — so a key press reaches the session exactly like a typed line does.
type pumpSink struct{ pump *tui.Pump }

func (s *pumpSink) Send(ctx context.Context, c session.Command) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.pump.Push(session.Input{Kind: session.InputCommand, Command: c})
	return nil
}

func newTestShell(t *testing.T) (*tui.Shell, *tui.Pump, *fakeSink, context.Context) {
	t.Helper()
	pump := tui.NewPump()
	sink := &fakeSink{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	shell := tui.NewShell(ctx, acceptanceWidth, pump, sink, cancel)
	return shell, pump, sink, ctx
}

// WHY: the event path reuses Render's format, so a drop, a failure or an unknown kind can never
// vanish silently; the timing is the one event without a line on screen, deliberately.
func TestShellPublishAppendsTheRenderedLine(t *testing.T) {
	shell, _, _, _ := newTestShell(t)
	events := []session.Event{
		{Kind: session.KindState, Mode: "listening"},
		{Kind: session.KindTranscript, Text: "hallo"},
		{Kind: session.KindTutorText, Text: "Sehr gut"},
		{Kind: session.KindTiming, Stage: session.StageLLM, DurationMS: 12},
		{Kind: session.KindDropped, Text: "rewind", Reason: session.ReasonUnknownCommand},
		{Kind: session.KindFailure, Stage: session.StageLLM, Text: "llm unavailable"},
		{Kind: session.EventKind("level-up"), Text: "B1"},
	}
	for _, e := range events {
		shell.Publish(e)
	}
	want := tui.Render(events, acceptanceWidth)
	if got := shell.View(); !reflect.DeepEqual(got, want) {
		t.Errorf("View after the stream:\n got:  %q\n want: %q", got, want)
	}
}

func TestShellKeyPressSendsTheBoundCommands(t *testing.T) {
	shell, _, sink, _ := newTestShell(t)
	if err := shell.KeyPress(tui.KeyRepeatTarget); err != nil {
		t.Errorf("KeyPress(repeat-target) = %v, want nil", err)
	}
	if err := shell.KeyPress(tui.KeyListenAgain); err != nil {
		t.Errorf("KeyPress(listen-again) = %v, want nil", err)
	}
	want := []session.Command{session.CommandRepeatTarget, session.CommandListenAgain}
	if !reflect.DeepEqual(sink.sent, want) {
		t.Errorf("the sink received %q, want %q", sink.sent, want)
	}
}

func TestShellKeyPressUnknownKeyIsIgnored(t *testing.T) {
	shell, _, sink, ctx := newTestShell(t)
	if err := shell.KeyPress(tui.Key("x")); err != nil {
		t.Errorf("KeyPress(unknown) = %v, want nil: an unknown key is ignored silently", err)
	}
	if len(sink.sent) != 0 {
		t.Errorf("the sink received %q, want nothing", sink.sent)
	}
	select {
	case <-ctx.Done():
		t.Error("KeyPress(unknown) cancelled the run: an unknown key is not quit")
	default:
	}
}

// WHY: quit and Ctrl-C cancel the run and send NOTHING — quit is not a session command (keys.go);
// Ctrl-C is not a binding either, the shell maps it to the quit behavior itself.
func TestShellKeyPressQuitAndCtrlCSendNothing(t *testing.T) {
	for _, key := range []tui.Key{tui.KeyQuit, tui.Key("ctrl+c")} {
		shell, _, sink, ctx := newTestShell(t)
		if err := shell.KeyPress(key); err != nil {
			t.Errorf("KeyPress(%q) = %v, want nil", key, err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("KeyPress(%q) did not cancel the run context", key)
		}
		if len(sink.sent) != 0 {
			t.Errorf("KeyPress(%q) sent %q: quit is not a session command and must never reach a sink", key, sink.sent)
		}
	}
}

// WHY: pinned — the typed line becomes a turn-end input verbatim; leading and trailing whitespace
// is kept, normalization belongs to the machine's rules, and the input line is cleared.
func TestShellSubmitPushesTheTypedLineVerbatim(t *testing.T) {
	shell, pump, _, _ := newTestShell(t)
	const line = "  Ich möchte  ein Brot kaufen "
	shell.Type(line)
	shell.Submit()

	got := awaitNext(t, startNext(pump, context.Background()))
	if got.err != nil {
		t.Fatalf("Next = %v, want the typed line", got.err)
	}
	want := session.Input{Kind: session.InputTurnEnd, Text: line}
	if got.in != want {
		t.Errorf("the pump received %+v, want %+v: the line is verbatim", got.in, want)
	}
	if lines := shell.View(); len(lines) != 0 {
		t.Errorf("View after Submit = %q, want the input line cleared", lines)
	}
}

func TestShellSubmitIgnoresAnEmptyLine(t *testing.T) {
	shell, pump, _, _ := newTestShell(t)
	shell.Submit()
	done := startNext(pump, context.Background())
	select {
	case r := <-done:
		t.Fatalf("Submit on an empty line pushed (%+v, %v): only a non-empty line becomes a turn-end", r.in, r.err)
	case <-time.After(100 * time.Millisecond):
	}

	shell.Type("hallo")
	shell.Submit()
	got := awaitNext(t, done)
	want := session.Input{Kind: session.InputTurnEnd, Text: "hallo"}
	if got.err != nil || got.in != want {
		t.Errorf("Next = (%+v, %v), want (%+v, nil)", got.in, got.err, want)
	}
}

// WHY: pinned — only exactly "" is empty; a whitespace-only line is text, and the machine's rules
// normalize or reject it, not the shell.
func TestShellSubmitKeepsAWhitespaceOnlyLine(t *testing.T) {
	shell, pump, _, _ := newTestShell(t)
	shell.Type("   ")
	shell.Submit()

	got := awaitNext(t, startNext(pump, context.Background()))
	want := session.Input{Kind: session.InputTurnEnd, Text: "   "}
	if got.err != nil || got.in != want {
		t.Errorf("Next = (%+v, %v), want (%+v, nil)", got.in, got.err, want)
	}
}

// WHY: the input line appears AFTER the event lines with the learner's marker "> "; on Submit the
// line leaves the input line into the pump and the conductor's transcript event puts it back into
// the stream — the stream is never re-ordered or dropped.
func TestShellViewPutsTheInputLineAfterTheStream(t *testing.T) {
	shell, pump, _, _ := newTestShell(t)
	shell.Publish(session.Event{Kind: session.KindTranscript, Text: "hallo"})
	shell.Publish(session.Event{Kind: session.KindTutorText, Text: "Sehr gut"})
	shell.Type("ich möchte")

	want := []string{"> hallo", "< Sehr gut", "> ich möchte"}
	if got := shell.View(); !reflect.DeepEqual(got, want) {
		t.Errorf("View:\n got:  %q\n want: %q", got, want)
	}

	shell.Submit()
	got := awaitNext(t, startNext(pump, context.Background()))
	if got.err != nil || got.in.Text != "ich möchte" {
		t.Fatalf("Next = (%+v, %v), want the committed line", got.in, got.err)
	}
	shell.Publish(session.Event{Kind: session.KindTranscript, Text: "ich möchte"})
	want = []string{"> hallo", "< Sehr gut", "> ich möchte"}
	if after := shell.View(); !reflect.DeepEqual(after, want) {
		t.Errorf("View after Submit and the transcript event:\n got:  %q\n want: %q", after, want)
	}
}

// WHY: this mirrors how the conductor will drive the shell in production — the test plays the
// conductor: it pulls inputs from the pump and publishes the events the conductor would publish,
// while keys and typed text enter through the shell; the view shows the whole sequence.
func TestShellAndPumpDriveAScriptedSequence(t *testing.T) {
	pump := tui.NewPump()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	shell := tui.NewShell(ctx, acceptanceWidth, pump, &pumpSink{pump: pump}, cancel)

	pump.Push(session.Input{Kind: session.InputTurnEnd, Text: "ich möchte ein Brot kaufen"})
	if err := shell.KeyPress(tui.KeyListenAgain); err != nil {
		t.Fatalf("KeyPress(listen-again) = %v, want nil", err)
	}
	shell.Type("noch einmal bitte")
	shell.Submit()

	const inputs = 3
	pulled := 0
	for pulled < inputs {
		got := awaitNext(t, startNext(pump, context.Background()))
		if got.err != nil {
			t.Fatalf("Next = %v, want the scripted inputs", got.err)
		}
		switch got.in.Kind {
		case session.InputTurnEnd:
			shell.Publish(session.Event{Kind: session.KindTranscript, Text: got.in.Text})
		case session.InputCommand:
			if got.in.Command != session.CommandListenAgain {
				t.Errorf("the pump delivered command %q, want listen-again", got.in.Command)
			}
			shell.Publish(session.Event{Kind: session.KindDropped, Text: string(got.in.Command), Reason: session.ReasonNothingSpoken})
		default:
			t.Errorf("the pump delivered input %+v, want a turn-end or a command", got.in)
		}
		pulled++
	}
	pump.Close()
	if got := awaitNext(t, startNext(pump, context.Background())); !errors.Is(got.err, io.EOF) {
		t.Errorf("Next after Close = (%+v, %v), want io.EOF", got.in, got.err)
	}

	want := []string{
		"> ich möchte ein Brot kaufen",
		"! dropped listen-again (nothing-spoken)",
		"> noch einmal bitte",
	}
	if got := shell.View(); !reflect.DeepEqual(got, want) {
		t.Errorf("View after the scripted sequence:\n got:  %q\n want: %q", got, want)
	}
}
