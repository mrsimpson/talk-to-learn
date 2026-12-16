package tui_test

// WHY: the Bubble Tea model is the wiring's adapter around the shell core: it implements
// tea.Model, routes the terminal's messages to the *Shell, and carries the key policy — an EMPTY
// input line makes r/l/q commands, a NON-EMPTY line makes printable keys text, ctrl+c ALWAYS
// quits, backspace ALWAYS edits the line, unknown keys are ignored. The tests drive the model
// headlessly: Init/Update/View are called as plain methods — the program only ever delivers
// messages, so the tests deliver them and no terminal is involved.

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: the compile pin — the wiring hands the model to tea.NewProgram; the interface is the
// contract, and a missing or misnamed method fails here, not in the composition root.
var _ tea.Model = (*tui.Model)(nil)

// WHY: the event message is what program.Send carries from the conductor's goroutine into the
// single UI goroutine — the shell's Publish is an unlocked append and NOT goroutine-safe, so the
// wiring marshals every event through Update (the WHY in shell.go). The compile pin fixes the
// field: the Send site must stay honest.
var _ tea.Msg = tui.EventMsg{Event: session.Event{Kind: session.KindState}}

func newTestModel(t *testing.T) (*tui.Model, *tui.Shell, *fakeSink, context.Context) {
	t.Helper()
	shell, _, sink, ctx := newTestShell(t)
	return tui.NewModel(shell), shell, sink, ctx
}

// WHY: exactly what the terminal reports: a printable press carries Text and Code, ctrl+c is
// Code 'c' with the ctrl modifier and no Text, backspace is Code 127. The tests drive the model
// with the real key events the program delivers, not with shortcuts of our own invention.
func pressRune(r rune) tea.Msg {
	return tea.KeyPressMsg(tea.Key{Text: string(r), Code: r})
}

func pressCtrl(r rune) tea.Msg {
	return tea.KeyPressMsg(tea.Key{Code: r, Mod: tea.ModCtrl})
}

func pressBackspace() tea.Msg {
	return tea.KeyPressMsg(tea.Key{Code: tea.KeyBackspace})
}

func pressSpecial(code rune) tea.Msg {
	return tea.KeyPressMsg(tea.Key{Code: code})
}

// WHY: the policy's core pin — on an EMPTY line r and l are the key contract's commands (keys.go)
// and reach the sink; an empty line means "no text in progress", so the bound keys mean what the
// bindings say. C1 has no asynchronous work — commands flow through the sink, never a tea.Cmd —
// and the model mutates the shell in place, so Update returns the same model.
func TestModelEmptyLineRoutesCommandKeys(t *testing.T) {
	m, _, sink, ctx := newTestModel(t)

	if got, cmd := m.Update(pressRune('r')); got != m || cmd != nil {
		t.Errorf("Update(repeat-target) = (%v, %v), want the same model and no command", got, cmd)
	}
	if got, cmd := m.Update(pressRune('l')); got != m || cmd != nil {
		t.Errorf("Update(listen-again) = (%v, %v), want the same model and no command", got, cmd)
	}

	want := []session.Command{session.CommandRepeatTarget, session.CommandListenAgain}
	if !reflect.DeepEqual(sink.sent, want) {
		t.Errorf("the sink received %q, want %q", sink.sent, want)
	}
	select {
	case <-ctx.Done():
		t.Error("the command keys cancelled the run: only q and ctrl+c quit")
	default:
	}
}

// WHY: q on an EMPTY line is quit: it cancels the run and sends NOTHING — quit is not a session
// command (keys.go).
func TestModelEmptyLineQuitKeyCancelsTheRun(t *testing.T) {
	m, _, sink, ctx := newTestModel(t)
	m.Update(pressRune('q'))
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the quit key did not cancel the run context")
	}
	if len(sink.sent) != 0 {
		t.Errorf("the quit key sent %q: quit is not a session command", sink.sent)
	}
}

// WHY: on a NON-EMPTY line every printable key is text — including r, l and q: mid-word those
// runes belong to the word, not to the command vocabulary, and they must not send, quit, or do
// anything else.
func TestModelNonEmptyLineTypesPrintableKeys(t *testing.T) {
	m, _, sink, ctx := newTestModel(t)

	for _, r := range "hi" {
		m.Update(pressRune(r))
	}
	for _, r := range "rlq" {
		m.Update(pressRune(r))
	}

	if got := m.View().Content; got != "> hirql" {
		t.Errorf("View = %q, want the typed line \"> hirql\": on a non-empty line the command keys are text", got)
	}
	if len(sink.sent) != 0 {
		t.Errorf("the sink received %q: the command keys typed into the line instead", sink.sent)
	}
	select {
	case <-ctx.Done():
		t.Error("q typed into the line cancelled the run: only an empty line's q quits")
	default:
	}
}

// WHY: printable keys also type on an EMPTY line — that is how a line starts at all; only the
// bound keys (r/l/q) mean something else while the line is empty.
func TestModelTypesPrintableKeysOnAnEmptyLine(t *testing.T) {
	m, _, sink, ctx := newTestModel(t)
	m.Update(pressRune('h'))
	m.Update(pressRune('e'))

	if got := m.View().Content; got != "> he" {
		t.Errorf("View = %q, want \"> he\"", got)
	}
	if len(sink.sent) != 0 {
		t.Errorf("the sink received %q, want nothing", sink.sent)
	}
	select {
	case <-ctx.Done():
		t.Error("typing cancelled the run")
	default:
	}
}

// WHY: ctrl+c is the terminal's interrupt key, not a binding (the WHY in shell.go): it ALWAYS
// quits — cancels the run, sends nothing, submits nothing — regardless of the line's state.
func TestModelCtrlCAlwaysQuits(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
	}{
		{name: "empty line", line: ""},
		{name: "typed line", line: "hallo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _, sink, ctx := newTestModel(t)
			for _, r := range tc.line {
				m.Update(pressRune(r))
			}

			m.Update(pressCtrl('c'))

			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("ctrl+c did not cancel the run context")
			}
			if len(sink.sent) != 0 {
				t.Errorf("ctrl+c sent %q: it is not a session command", sink.sent)
			}
		})
	}
}

// WHY: ctrl+c is not a binding of the key contract (keys.go has no ctrl+c entry), but it is part
// of the shell's key vocabulary; the constant keeps its value when it moves into keys.go.
func TestKeyCtrlCStaysInTheVocabulary(t *testing.T) {
	if tui.KeyCtrlC != "ctrl+c" {
		t.Errorf("KeyCtrlC = %q, want \"ctrl+c\"", tui.KeyCtrlC)
	}
}

// WHY: backspace removes the last RUNE, not the last byte — the learner's line and the tutor's
// texts are full of umlauts; cutting a byte would leave a broken rune on screen.
func TestShellBackspaceRemovesTheLastRune(t *testing.T) {
	shell, _, _, _ := newTestShell(t)
	shell.Type("für")
	shell.Backspace()
	if got := shell.View(); !reflect.DeepEqual(got, []string{"> fü"}) {
		t.Errorf("View = %q, want the line without its last rune (the multibyte ü whole)", got)
	}
}

// WHY: backspace on an empty line is a no-op and must not panic — the terminal sends it freely.
func TestShellBackspaceOnAnEmptyLineIsANoOp(t *testing.T) {
	shell, _, _, _ := newTestShell(t)
	shell.Backspace()
	if got := shell.View(); len(got) != 0 {
		t.Errorf("View = %q, want no lines", got)
	}
}

// WHY: the terminal's backspace press reaches the model as Code 127 and edits the line; on an
// empty line it changes nothing.
func TestModelBackspaceEditsTheLine(t *testing.T) {
	m, _, _, _ := newTestModel(t)
	m.Update(pressRune('h'))
	m.Update(pressRune('i'))
	m.Update(pressBackspace())
	if got := m.View().Content; got != "> h" {
		t.Errorf("View = %q, want \"> h\"", got)
	}

	fresh, _, _, _ := newTestModel(t)
	fresh.Update(pressBackspace())
	if got := fresh.View().Content; got != "" {
		t.Errorf("View = %q, want the empty view", got)
	}
}

// WHY: keys outside the policy — arrows, function keys, and ctrl-modified keys other than
// ctrl+c — are ignored: nothing is sent, typed, edited, or cancelled.
func TestModelIgnoresUnknownKeys(t *testing.T) {
	m, _, sink, ctx := newTestModel(t)
	m.Update(pressRune('x'))
	for _, msg := range []tea.Msg{
		pressSpecial(tea.KeyUp),
		pressSpecial(tea.KeyF1),
		pressCtrl('d'),
	} {
		m.Update(msg)
	}

	if got := m.View().Content; got != "> x" {
		t.Errorf("View = %q, want the line untouched by the unknown keys", got)
	}
	if len(sink.sent) != 0 {
		t.Errorf("the sink received %q, want nothing", sink.sent)
	}
	select {
	case <-ctx.Done():
		t.Error("an unknown key cancelled the run: only q (empty line) and ctrl+c quit")
	default:
	}
}

// WHY: the program may deliver key release events too; the policy reacts to PRESSES only — a
// release must not type, send, edit, or cancel a second time.
func TestModelIgnoresKeyReleaseEvents(t *testing.T) {
	m, _, sink, ctx := newTestModel(t)
	m.Update(pressRune('h'))
	m.Update(tea.KeyReleaseMsg(tea.Key{Text: "h", Code: 'h'}))
	m.Update(tea.KeyReleaseMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl}))

	if got := m.View().Content; got != "> h" {
		t.Errorf("View = %q, want the line typed exactly once", got)
	}
	if len(sink.sent) != 0 {
		t.Errorf("the sink received %q, want nothing", sink.sent)
	}
	select {
	case <-ctx.Done():
		t.Error("a key release cancelled the run: releases are not presses")
	default:
	}
}

// WHY: the conductor's events enter the UI goroutine through program.Send as EventMsg; Update
// publishes them into the shell, and the view renders the stream in Render's one-line-per-event
// format — the marshalling the shell's single-goroutine WHY demands.
func TestModelEventMsgPublishesAndRenders(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	events := []session.Event{
		{Kind: session.KindTranscript, Text: "hallo"},
		{Kind: session.KindTutorText, Text: "Sehr gut"},
	}
	for i, e := range events {
		if got, cmd := m.Update(tui.EventMsg{Event: e}); got != m || cmd != nil {
			t.Fatalf("Update(%d) = (%v, %v), want the same model and no command", i, got, cmd)
		}
	}

	if got := m.View().Content; got != "> hallo\n< Sehr gut" {
		t.Errorf("View = %q, want %q", got, "> hallo\n< Sehr gut")
	}
}

// WHY: the resize seam exists from day one — Bubble Tea reports the terminal size as
// WindowSizeMsg — but Render ignores width today: every line is verbatim and wrapping comes with
// the real layout work. The pin: the seam accepts the message, and the view still renders.
func TestModelWindowSizeMsgKeepsRendering(t *testing.T) {
	m, _, _, _ := newTestModel(t)
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTranscript, Text: "hallo"}})

	if got, cmd := m.Update(tea.WindowSizeMsg{Width: 40, Height: 10}); got != m || cmd != nil {
		t.Errorf("Update(WindowSizeMsg) = (%v, %v), want the same model and no command", got, cmd)
	}

	if got := m.View().Content; got != "> hallo" {
		t.Errorf("View = %q, want the stream still rendered after the resize", got)
	}
}

// WHY: the shell's side of the seam — Resize takes the width, and the view is unchanged because
// Render ignores width until wrapping exists; when wrapping lands, this pin is what changes.
func TestShellResizeKeepsTheViewUntilWrappingExists(t *testing.T) {
	shell, _, _, _ := newTestShell(t)
	shell.Publish(session.Event{Kind: session.KindTranscript, Text: "hallo"})
	before := shell.View()

	shell.Resize(40)

	if got := shell.View(); !reflect.DeepEqual(got, before) {
		t.Errorf("View after Resize(40) = %q, want %q: Render ignores width today", got, before)
	}
}

// WHY: the view is the shell's lines joined with newlines — the stream first, then the input
// line — exactly Shell.View's format, so the screen is the same with or without the Bubble Tea
// wrapping; an empty shell renders the empty string.
func TestModelViewJoinsTheShellLines(t *testing.T) {
	m, shell, _, _ := newTestModel(t)

	if got := m.View().Content; got != "" {
		t.Errorf("View of a fresh model = %q, want the empty string", got)
	}

	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTranscript, Text: "hallo"}})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: "Sehr gut"}})
	m.Update(pressRune('i'))
	m.Update(pressRune('c'))

	var view tea.View = m.View()
	if got := view.Content; got != "> hallo\n< Sehr gut\n> ic" {
		t.Errorf("View = %q, want the stream lines and then the input line, \"> hallo\\n< Sehr gut\\n> ic\"", got)
	}
	if joined := strings.Join(shell.View(), "\n"); view.Content != joined {
		t.Errorf("View = %q, want exactly the shell's lines joined: %q", view.Content, joined)
	}
}

// WHY: the model starts nothing — the shell is built by the wiring and the conductor runs beside
// the program, so Init has no work to do; a command here would belong to the wiring, not the
// model.
func TestModelInitStartsNothing(t *testing.T) {
	m, _, _, _ := newTestModel(t)
	if cmd := m.Init(); cmd != nil {
		t.Errorf("Init = %v, want nil: the model starts nothing", cmd)
	}
}
