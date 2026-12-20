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

	// WHY: the speech toggle the wiring installs — the 's' key flips the voice switch through it
	// and the new state feeds the status bar. Nil (the text-only runs, the tests) leaves 's'
	// inert and promises no voice.
	speechToggle func() bool
	speechOn     bool
}

func NewShell(ctx context.Context, width int, pump *Pump, sink session.CommandSink, cancel context.CancelFunc) *Shell {
	return &Shell{ctx: ctx, width: width, pump: pump, sink: sink, cancel: cancel}
}

func (s *Shell) Publish(e session.Event) {
	s.events = append(s.events, e)
}

func (s *Shell) KeyPress(key Key) error {
	switch key {
	case KeyCtrlC:
		s.cancel()
		return nil
	case KeySpeech:
		// WHY: the speech toggle is wiring, not a session command — it flips the voice switch
		// in-process and never reaches the sink (the conductor never learns of it).
		if s.speechToggle != nil {
			s.speechOn = s.speechToggle()
		}
		return nil
	}
	return HandleKey(s.ctx, key, s.sink, s.cancel)
}

// WHY: the wiring installs the toggle — the 's' key flips the voice switch through it.
func (s *Shell) SetSpeechToggle(toggle func() bool) {
	s.speechToggle = toggle
}

// WHY: the status bar shows the speech state only when a voice exists at all — available tells
// whether the wiring installed a toggle; on tells whether the tutor speaks now.
func (s *Shell) SpeechAvailable() bool { return s.speechToggle != nil }

func (s *Shell) SpeechOn() bool { return s.speechOn }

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

// WHY: the events are the UI's whole truth, in stream order — the model's View renders them
// (conversation, status bar, input line); the shell keeps them and the input line. The slice is
// the shell's own: readers observe, never mutate.
func (s *Shell) Events() []session.Event {
	return s.events
}
