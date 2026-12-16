// The contract of if-ui is defined here: events from the session (state, transcripts, highlight
// positions, timings) and commands to it. Plain data with a documented, language-neutral encoding.
package session

import "context"

// EventKind names what a session event is.
type EventKind string

const (
	// KindTranscript: the learner said something; Text is the transcript.
	KindTranscript EventKind = "transcript"
	// KindState: the machine entered Mode.
	KindState EventKind = "state"
	// KindTiming: a stage took DurationMS milliseconds.
	KindTiming EventKind = "timing"
	// KindTutorText: the text that is about to be spoken to the learner.
	KindTutorText EventKind = "tutor-text"
	// KindDropped: an input was dropped; Text is the input (the transcript or the command as
	// sent, empty for an empty command), Reason says why: ReasonBargeIn, ReasonUnknownCommand or
	// ReasonNothingSpoken.
	KindDropped EventKind = "dropped"
	// KindFailure: a stage failed; Text is the error text.
	KindFailure EventKind = "failure"
)

// Stage names a measured step of a turn.
type Stage string

const (
	// StageListen: from asking the input source for the next input until the transcript arrived.
	StageListen Stage = "listen"
	// StageLLM: the duration of an LLM request.
	StageLLM Stage = "llm"
	// StageSpeak: the duration of speaking one text.
	StageSpeak Stage = "speak"
)

// The Reasons of a KindDropped event. A client may switch on them.
const (
	// ReasonBargeIn: a transcript arrived while the LLM request was in flight; Text is the transcript.
	ReasonBargeIn = "barge-in"
	// ReasonUnknownCommand: the command is not in the session's vocabulary (or is empty); Text is
	// the command as sent. The machine never saw it.
	ReasonUnknownCommand = "unknown-command"
	// ReasonNothingSpoken: listen-again before anything was spoken; Text is the command name.
	ReasonNothingSpoken = "nothing-spoken"
)

// Event is one entry of the session's event stream. It is plain data; its JSON encoding is the
// language-neutral contract: kind, text, mode, stage, duration_ms, reason. Text, mode, stage and
// reason are omitted when empty. duration_ms is never omitted, so a client never has to read
// "missing" as "zero". Reader's rule: duration_ms is meaningful only on timing events; on other
// kinds it has no meaning — the encoder may write 0 there, and a reader must ignore it.
type Event struct {
	Kind       EventKind `json:"kind"`
	Text       string    `json:"text,omitempty"`
	Mode       string    `json:"mode,omitempty"`
	Stage      Stage     `json:"stage,omitempty"`
	DurationMS int64     `json:"duration_ms"`
	Reason     string    `json:"reason,omitempty"`
}

// Listener receives the events of a session, in order. Publish must not block for long: the
// session calls it synchronously.
type Listener interface {
	Publish(Event)
}

// CommandSink is the inbound command path of if-ui: a user interface sends commands of the
// session's vocabulary to the session. A plain interface — no channels and no func fields, so the
// transport stays out of the contract (ADR 0001 §6); the composition root wires the real sink.
type CommandSink interface {
	Send(ctx context.Context, c Command) error
}
