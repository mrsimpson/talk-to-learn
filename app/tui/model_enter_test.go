package tui_test

// WHY: Enter is the submit key and its policy lives in the model — the adapter — not in the
// shell: on a NON-EMPTY line Enter pushes the line verbatim as a turn-end into the pump and
// clears it; on an EMPTY line it does nothing. The tests drive the real key event the terminal
// reports (Code KeyEnter, empty Text) and observe the pump boundary — the conductor's side of the
// contract — plus the shell's line state.

import (
	"context"
	"testing"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: exactly what the terminal reports for Enter — Code KeyEnter and NO Text: the key decoder
// maps the CR byte to a bare Key{Code: KeyEnter}, so a line submits on the code, not on text.
func pressEnter() tea.Msg {
	return tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter})
}

// WHY: the premise — Enter on a non-empty line submits: the pump receives the turn-end verbatim,
// the input line is cleared, and nothing else happens: no command is sent, nothing is cancelled.
func TestModelEnterOnANonEmptyLineSubmitsTheLine(t *testing.T) {
	shell, pump, sink, ctx := newTestShell(t)
	m := tui.NewModel(shell)

	for _, r := range "hi" {
		m.Update(pressRune(r))
	}
	if got, cmd := m.Update(pressEnter()); got != m || cmd != nil {
		t.Errorf("Update(Enter) = (%v, %v), want the same model and no command", got, cmd)
	}

	got := awaitNext(t, startNext(pump, context.Background()))
	if got.err != nil {
		t.Fatalf("Next = %v, want the submitted line: Enter must push the turn-end into the pump", got.err)
	}
	want := session.Input{Kind: session.InputTurnEnd, Text: "hi"}
	if got.in != want {
		t.Errorf("the pump received %+v, want %+v: the line submits verbatim", got.in, want)
	}
	if lines := shell.View(); len(lines) != 0 {
		t.Errorf("View after Enter = %q, want the input line cleared", lines)
	}
	if len(sink.sent) != 0 {
		t.Errorf("the sink received %q, want nothing: Enter submits, it is not a command key", sink.sent)
	}
	select {
	case <-ctx.Done():
		t.Error("Enter cancelled the run: only q (empty line) and ctrl+c quit")
	default:
	}
}

// WHY: Enter on an EMPTY line does nothing — "no text in progress" means there is nothing to
// submit; the key must not push, send, edit, or cancel.
func TestModelEnterOnAnEmptyLineDoesNothing(t *testing.T) {
	shell, pump, sink, ctx := newTestShell(t)
	m := tui.NewModel(shell)

	m.Update(pressEnter())

	select {
	case r := <-startNext(pump, context.Background()):
		t.Fatalf("Enter on an empty line pushed (%+v, %v): only a non-empty line submits", r.in, r.err)
	case <-time.After(100 * time.Millisecond):
	}
	if lines := shell.View(); len(lines) != 0 {
		t.Errorf("View = %q, want the empty view", lines)
	}
	if len(sink.sent) != 0 {
		t.Errorf("the sink received %q, want nothing", sink.sent)
	}
	select {
	case <-ctx.Done():
		t.Error("Enter cancelled the run")
	default:
	}
}

// WHY: the line state is re-checked on every Enter — after backspacing to empty, Enter is the
// empty-line key again and submits nothing.
func TestModelEnterAfterBackspacingToEmptySubmitsNothing(t *testing.T) {
	shell, pump, _, _ := newTestShell(t)
	m := tui.NewModel(shell)

	m.Update(pressRune('h'))
	m.Update(pressRune('i'))
	m.Update(pressBackspace())
	m.Update(pressBackspace())
	m.Update(pressEnter())

	select {
	case r := <-startNext(pump, context.Background()):
		t.Fatalf("Enter after backspacing to empty pushed (%+v, %v): the line is empty, there is nothing to submit", r.in, r.err)
	case <-time.After(100 * time.Millisecond):
	}
}
