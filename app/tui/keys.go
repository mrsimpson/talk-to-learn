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
	// WHY: the one-shot speech of the last practice sentence (live run 10) — a session command
	// like the others, not a mode: the tutor is text-first, and 's voices the sentence to say once.
	KeySpeech Key = "s"
	// WHY: signs, not letters: a sentence typed on the empty line often starts with a letter.
	KeyParts       Key = "+"
	KeyExpressions Key = "#"
	// WHY: the microphone mute (live run 10) — not a session command and not in Bindings: it
	// toggles the wiring's mic mute in-process (the bridge drops transcripts while muted), so it
	// never reaches the sink. Like ctrl+c the shell handles it itself.
	KeyMute Key = "m"
	// WHY: the voice mode toggle — like the mute, not a session command and not in Bindings: it
	// cycles the wiring's voice mode in-process (the mode voice filters on it), so it never
	// reaches the sink. The shell handles it itself.
	KeyVoiceMode Key = "v"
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
	{Key: KeySpeech, Command: session.CommandSpeakLast},
	{Key: KeyExpressions, Command: session.CommandListExpressions},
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
