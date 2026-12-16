package session

import "context"

// InputKind names what an input of the session is.
type InputKind string

const (
	// InputTurnEnd: the learner finished a turn; Text carries the confirmed transcript.
	InputTurnEnd InputKind = "turn-end"
	// InputCommand: the learner gave a UI command; Command names it.
	InputCommand InputKind = "command"
)

// Command is a command of the learner, in the session's own vocabulary. The session owns the
// names: a client sends them, the conductor maps the ones that concern the machine to the
// machine's vocabulary. A name outside this vocabulary is rejected by the session itself, visibly
// (ReasonUnknownCommand).
type Command string

const (
	// CommandRepeatTarget: the learner asks to hear the target sentence again. The conductor
	// routes it through the machine (conversation.CommandRepeatTarget).
	CommandRepeatTarget Command = "repeat-target"
	// CommandListenAgain: the learner asks to hear the last spoken text again. A session-level
	// command: the conductor replays the text, the machine is not involved.
	CommandListenAgain Command = "listen-again"
)

// Input is one thing the learner did, as plain data. Its JSON encoding is language-neutral:
// kind, text, command; text and command are omitted when empty. Text is set for InputTurnEnd,
// Command for InputCommand.
type Input struct {
	Kind    InputKind `json:"kind"`
	Text    string    `json:"text,omitempty"`
	Command Command   `json:"command,omitempty"`
}

// InputSource is the merged stream of everything the learner does: confirmed transcripts and UI
// commands share one queue, so a command wakes the conductor while the learner is silent. The
// transcripts come from the voice pipeline, the commands from the UI; the implementation (the M3
// pump) merges them in arrival order.
type InputSource interface {
	// Next blocks until the next input arrives. io.EOF means the source has no more inputs; a
	// done ctx returns the ctx error. Inputs are delivered in arrival order, each exactly once.
	Next(ctx context.Context) (Input, error)
	// DrainTurnEnds takes the turn-end inputs that arrived in the meantime out of the queue,
	// without blocking, oldest first. Contract: it drains the SAME queue Next reads. A drained
	// input is never delivered again by Next, so an implementation must take the inputs out, not
	// peek at them; otherwise a barge-in transcript would surface twice (once as dropped, once as
	// a fresh turn). COMMANDS STAY QUEUED, in order, and the next Next delivers them: a key press
	// during an LLM request is not a barge-in and must not be lost.
	//
	// PROVISIONAL (M2): DrainTurnEnds exists so the synchronous conductor can see the transcripts
	// that arrived while the LLM was running. With the real voice (M3) the conductor gets an
	// internal pump that cancels the turn pipeline, and DrainTurnEnds is retired together with
	// the RED change that replaces the barge-in test.
	DrainTurnEnds() []Input
}
