// The contract of if-terminal is defined here: the key bindings of the terminal interface, which
// keys the learner presses and what they mean. The screen layout — the rendering of the event
// stream — lives in render.go.
package tui

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// Key is a plain string key of the terminal interface.
type Key string

const (
	// KeyRepeatTarget: the learner asks to hear the target sentence again.
	KeyRepeatTarget Key = "r"
	// KeyListenAgain: the learner asks to hear the last spoken text again.
	KeyListenAgain Key = "l"
	// KeyQuit: the learner ends the run. Quit is not a session command and never reaches a sink.
	KeyQuit Key = "q"
)

// Binding is a key and its meaning. A binding is EITHER a session command OR quit, never both.
type Binding struct {
	Key     Key             `json:"key"`
	Command session.Command `json:"command,omitempty"`
	Quit    bool            `json:"quit,omitempty"`
}

// Bindings is the fixed table of the key contract, plain data. Its JSON encoding is the stable,
// testable encoding of the contract: key, command (omitted when empty), quit (omitted when false).
var Bindings = []Binding{
	{Key: KeyRepeatTarget, Command: session.CommandRepeatTarget},
	{Key: KeyListenAgain, Command: session.CommandListenAgain},
	{Key: KeyQuit, Quit: true},
}

// BindingFor returns the binding of a key; ok is false for an unbound key.
func BindingFor(key Key) (Binding, bool) {
	for _, b := range Bindings {
		if b.Key == key {
			return b, true
		}
	}
	return Binding{}, false
}

// HandleKey applies one key press: a command binding sends the command to the sink with the
// caller's ctx and returns the sink's error; the quit binding calls cancel and sends NOTHING
// (quit is not a session command); an unknown key is ignored silently — no command, no crash, nil
// error. The TUI sends only commands of the session vocabulary; it does not validate them (the
// session rejects unknown commands visibly, ReasonUnknownCommand).
func HandleKey(ctx context.Context, key Key, sink session.CommandSink, cancel context.CancelFunc) error {
	b, ok := BindingFor(key)
	if !ok {
		return nil
	}
	if b.Quit {
		cancel()
		return nil
	}
	return sink.Send(ctx, b.Command)
}
