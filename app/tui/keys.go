package tui

import (
	"github.com/mrsimpson/talk-to-learn/app/session"
)

type Key string

const (
	KeyRepeatTarget Key = "r"
	KeyListenAgain  Key = "l"
	// WHY: quit is not a session command and never reaches a sink — it cancels the run in-process.
	KeyQuit Key = "q"
	// WHY: the speech toggle is not a session command either — it flips the wiring's voice switch
	// in-process (live run 10: the tutor does not speak by default). Like ctrl+c it never reaches
	// the sink; the shell calls the toggle the composition root installed.
	KeySpeech Key = "s"
)

// WHY: ctrl+c is the terminal's interrupt key, not a binding of the key contract (Bindings); the
// shell maps it to quit itself, so the wiring only forwards what the terminal reports.
const KeyCtrlC Key = "ctrl+c"

// WHY: a binding is EITHER a session command OR quit, never both — the two meanings must not mix.
type Binding struct {
	Key     Key             `json:"key"`
	Command session.Command `json:"command,omitempty"`
	Quit    bool            `json:"quit,omitempty"`
}

// WHY: the JSON encoding is the stable, testable encoding of the contract.
var Bindings = []Binding{
	{Key: KeyRepeatTarget, Command: session.CommandRepeatTarget},
	{Key: KeyListenAgain, Command: session.CommandListenAgain},
	{Key: KeyQuit, Quit: true},
}

func BindingFor(key Key) (Binding, bool) {
	for _, b := range Bindings {
		if b.Key == key {
			return b, true
		}
	}
	return Binding{}, false
}
