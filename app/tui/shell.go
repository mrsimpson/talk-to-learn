package tui

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: ctrl+c is the terminal's interrupt key, not a binding of the key contract (keys.go); the
// shell maps it to quit itself, so the wiring only forwards what the terminal reports.
const KeyCtrlC Key = "ctrl+c"

// WHY: goroutine-free on purpose — every entry point runs in the single UI goroutine the wiring
// chooses, so the shell needs no lock; the conductor's synchronous Publish calls are marshalled
// into that goroutine by the wiring, never by the core. Only the Pump crosses goroutines.
type Shell struct {
	ctx    context.Context
	width  int
	pump   *Pump
	sink   session.CommandSink
	cancel context.CancelFunc

	events []session.Event
	input  string
}

func NewShell(ctx context.Context, width int, pump *Pump, sink session.CommandSink, cancel context.CancelFunc) *Shell {
	return &Shell{ctx: ctx, width: width, pump: pump, sink: sink, cancel: cancel}
}

func (s *Shell) Publish(e session.Event) {
	s.events = append(s.events, e)
}

func (s *Shell) KeyPress(key Key) error {
	if key == KeyCtrlC {
		s.cancel()
		return nil
	}
	return HandleKey(s.ctx, key, s.sink, s.cancel)
}

// WHY: only exactly "" is empty — a whitespace-only line is text that the machine's rules
// normalize or reject, never something the shell judges.
func (s *Shell) Submit() {
	if s.input == "" {
		return
	}
	s.pump.Push(session.Input{Kind: session.InputTurnEnd, Text: s.input})
	s.input = ""
}

func (s *Shell) Type(text string) {
	s.input += text
}

// WHY: the input line is not part of the stream — after Submit the conductor's transcript event
// is what puts the line back, so the stream is never re-ordered or dropped.
func (s *Shell) View() []string {
	lines := Render(s.events, s.width)
	if s.input != "" {
		lines = append(lines, "> "+s.input)
	}
	return lines
}
