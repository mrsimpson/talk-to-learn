package input

type Kind string

const (
	KindTurnEnd Kind = "turn-end"
	KindCommand Kind = "command"
)

// WHY: the session owns the command names; a name outside the vocabulary is rejected visibly by
// the session itself (ReasonUnknownCommand), never passed to the machine.
type Command string

const (
	CommandRepeatTarget Command = "repeat-target"
	// WHY: session-level — the conductor replays the last spoken text; the machine is not involved.
	CommandListenAgain Command = "listen-again"
	// WHY: session-level — the conductor voices the last practice sentence (the target-language
	// sentence to say) on demand; the machine is not involved. The tutor is text-first by default
	// (live run 10): this is the explicit "hear it" action.
	CommandSpeakLast Command = "speak-last"
	// WHY: session-level — the list lives in the store, so the interface asks for it. After that
	// the session publishes every change by itself.
	CommandListExpressions Command = "list-expressions"
)

// WHY: the JSON encoding is the language-neutral wire contract — plain data, no engine types;
// text and command are omitted when empty.
type Input struct {
	Kind    Kind    `json:"kind"`
	Text    string  `json:"text,omitempty"`
	Command Command `json:"command,omitempty"`
}

// WHY: the one way into the session, for a spoken turn, a typed line and a command alike, so a
// command wakes the conductor while the learner is silent. Close ends the stream of inputs: a
// client that can no longer deliver ends the session visibly instead of leaving it waiting.
type Sink interface {
	Push(Input)
	Close()
}
