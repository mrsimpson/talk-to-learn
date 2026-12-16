// The contract of if-voice is defined here: commands to the voice and events from it, as typed
// messages. The types come with the voice milestones; this file names the port.
package voice

import "context"

// EventKind names what a voice event is.
type EventKind string

const (
	// EventTurnEnd: the learner finished a turn; Text carries the confirmed transcript.
	EventTurnEnd EventKind = "turn-end"
)

// Event is something the voice reports. Text is set for EventTurnEnd.
type Event struct {
	Kind EventKind
	Text string
}

// SpeakCommand asks the voice to say Text to the learner, verbatim. Cleaning the text for speech
// is the voice's business, not the caller's.
type SpeakCommand struct {
	Text string
}

// Voice is the port to the voice pipeline. Every blocking call takes a context.
type Voice interface {
	// Next blocks until the next event arrives. io.EOF means the voice has no more events.
	Next(ctx context.Context) (Event, error)
	// Pending returns the events that arrived in the meantime, without blocking, oldest first.
	// Contract: Pending drains the SAME queue Next reads — an event returned by Pending is never
	// delivered again by Next. A real implementation must therefore take the events out of the
	// queue, not peek at it; otherwise a barge-in transcript would surface twice (once as dropped,
	// once as a fresh turn).
	//
	// PROVISIONAL (M2): Pending exists so the synchronous conductor can see the transcript that
	// arrived while the LLM was running. With the real voice (M3) the conductor gets an internal
	// pump and Pending is retired together with the RED change that replaces the barge-in test.
	Pending() []Event
	// Speak blocks until the text has been spoken or ctx is done.
	Speak(ctx context.Context, cmd SpeakCommand) error
}
