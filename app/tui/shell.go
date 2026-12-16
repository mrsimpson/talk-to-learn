package tui

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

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

func (s *Shell) Line() string {
	return s.input
}

func (s *Shell) Width() int {
	return s.width
}

// WHY: backspace removes the last RUNE, not the last byte — the line is full of umlauts and a
// byte cut would leave a broken rune on screen.
func (s *Shell) Backspace() {
	runes := []rune(s.input)
	if len(runes) == 0 {
		return
	}
	s.input = string(runes[:len(runes)-1])
}

// WHY: the resize seam is two-part — the shell records the width, but its own view stays
// verbatim: the wrapping happens at the tea boundary, where the Model wraps the shell's lines at
// the width it received (see Model.View), and Render keeps rendering the semantic lines.
func (s *Shell) Resize(width int) {
	s.width = width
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
