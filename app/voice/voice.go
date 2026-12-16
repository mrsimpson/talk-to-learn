// WHY: this port is output only — what the learner says arrives through session.InputSource,
// merged with the UI commands; nothing comes back through the voice port.
package voice

import "context"

// WHY: cleaning the text for speech is the voice's business, not the caller's — callers pass
// text verbatim.
type SpeakCommand struct {
	Text string
}

type Voice interface {
	Speak(ctx context.Context, cmd SpeakCommand) error
}
