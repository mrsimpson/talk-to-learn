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
	// ctx error; every input is delivered exactly once, in arrival order — the drain shares
	// this queue, so what Next has delivered must never be delivered again.
	Next(ctx context.Context) (Input, error)
	// WHY: a drained event must never come back through Next, or a barge-in transcript would
	// surface twice — as dropped, then as a fresh turn; so an implementation takes the inputs
	// out, never peeks. Commands stay queued, in order: a key press during an LLM request is
	// not a barge-in and must not be lost.
	//
	// WHY: PROVISIONAL (M2) — DrainTurnEnds lets the synchronous conductor see the transcripts
	// that arrived while the LLM ran; with the real voice (M3) the internal pump retires it
	// together with the RED change that replaces the barge-in test.
	DrainTurnEnds() []Input
}
