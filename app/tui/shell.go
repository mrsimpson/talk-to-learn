package tui

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
)

// WHY: goroutine-free on purpose — every entry point runs in the single UI goroutine the wiring
// chooses, so the shell needs no lock; the conductor's synchronous Publish calls are marshalled
// into that goroutine by the wiring, never by the core. Only the sink crosses goroutines.
type Shell struct {
	ctx    context.Context
	width  int
	sink   input.Sink
	cancel context.CancelFunc

	events []events.Event
	input  string

	// WHY: the mic-mute toggle the wiring installs — 'm' flips the mute of the voice through it and
	// the new state feeds the status bar. Nil (the keyboard-only runs, the tests) leaves 'm' inert
	// and shows no mute, because there is no microphone to mute.
	muteToggle func() bool
	muted      bool

	// WHY: the voice-mode toggle the wiring installs — 'v' cycles the mode of the voice
	// through it (silent → conversation → hands-off) and the new mode feeds the status bar. Nil
	// (the keyboard-only runs, the tests) leaves 'v' inert and shows no mode, because there is
	// no voice to mode.
	voiceModeToggle func() string
	voiceMode       string
}

func NewShell(ctx context.Context, width int, sink input.Sink, cancel context.CancelFunc) *Shell {
	return &Shell{ctx: ctx, width: width, sink: sink, cancel: cancel}
}

func (s *Shell) Publish(e events.Event) {
	s.events = append(s.events, e)
}

func (s *Shell) KeyPress(key Key) {
	switch key {
	case KeyCtrlC:
		s.cancel()
		return
	case KeyMute:
		// WHY: the mute belongs to the voice and is no session command — it flips the mic mute in-process and
		// never reaches the sink (the conductor never learns of it).
		if s.muteToggle != nil {
			s.muted = s.muteToggle()
		}
		return
	case KeyVoiceMode:
		// WHY: the mode belongs to the voice and is no session command — it cycles the voice mode in-process
		// and never reaches the sink (the conductor never learns of it).
		if s.voiceModeToggle != nil {
			s.voiceMode = s.voiceModeToggle()
		}
		return
	}
	// WHY: the only error is a command after the end of the run, when nobody is left to act on it.
	_ = HandleKey(s.ctx, key, s.sink, s.cancel)
}

// WHY: the wiring installs the toggle — the 'm' key flips the mic mute through it.
func (s *Shell) SetMuteToggle(toggle func() bool) {
	s.muteToggle = toggle
}

// WHY: the wiring installs the toggle and the starting mode — 'v' cycles the voice mode through
// it, and the configured mode is what the chip shows before the first press.
func (s *Shell) SetVoiceModeToggle(cycle func() string, initial string) {
	s.voiceModeToggle = cycle
	s.voiceMode = initial
}

// WHY: VoiceMode reports the current voice mode for the status bar — empty when no toggle is
// installed; the keyboard-only runs have no mode to show.
func (s *Shell) VoiceMode() string { return s.voiceMode }

// WHY: HasVoiceModes reports whether the run has voices to speak with at all — the toggle is
// installed only when it does, so its absence is the keyboard-only case the header shows no mode.
func (s *Shell) HasVoiceModes() bool { return s.voiceModeToggle != nil }

// WHY: Muted reports the mic-mute state for the status bar — true only when a toggle is installed
// and 'm' has been pressed; the keyboard-only runs never mute.
func (s *Shell) Muted() bool { return s.muted }

// WHY: HasMic reports whether a microphone is wired at all — the toggle is installed only when the
// run has a mic, so its absence is the keyboard-only case the header shows as NO MIC.
func (s *Shell) HasMic() bool { return s.muteToggle != nil }

// WHY: only exactly "" is empty — a whitespace-only line is text that the machine's rules
// normalize or reject, never something the shell judges.
func (s *Shell) Submit() {
	if s.input == "" {
		return
	}
	s.sink.Push(input.Input{Kind: input.KindTurnEnd, Text: s.input})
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
func (s *Shell) Events() []events.Event {
	return s.events
}
