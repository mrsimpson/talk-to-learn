package session

import "context"

type InputKind string

const (
	InputTurnEnd InputKind = "turn-end"
	InputCommand InputKind = "command"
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
	Kind    InputKind `json:"kind"`
	Text    string    `json:"text,omitempty"`
	Command Command   `json:"command,omitempty"`
}

// WHY: transcripts and commands share one queue so a command wakes the conductor while the
// learner is silent — a conductor that only woke on voice events would not see the key press.
// The M3 pump merges the two sources in arrival order.
type InputSource interface {
	// WHY: io.EOF is the clean end of the stream (Run returns nil) and a done ctx returns the
	// ctx error; every input is delivered exactly once, in arrival order — an input that arrives
	// while the conductor is busy waits in the queue and comes back through the next Next, so
	// there is no second channel, nothing is lost and nothing is delivered twice.
	Next(ctx context.Context) (Input, error)
}
