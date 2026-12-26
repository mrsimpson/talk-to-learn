// WHY: this port is output only — what the learner says arrives through session.InputSource,
// merged with the UI commands; nothing comes back through the voice port.
package voice

import "context"

// WHY: cleaning the text for speech is the voice's business, not the caller's — callers pass
// text verbatim.
type SpeakCommand struct {
	Text string
	// WHY: the language the text is written in, as an ISO 639-1 code — the voice picks the
	// speaker for it. The conductor tags it from the practice marker: the practice sentence is
	// the target language, the guidance the mother tongue. Empty takes the engine's default.
	Language string
	// WHY: the layer of the text — the conductor tags it from the machine's effect
	// (feedback, scenario, practice, cue) so the voice mode can decide what reaches the air.
	// Empty means untagged; a mode speaks an untagged text wherever it speaks at all.
	Content string
}

type Voice interface {
	Speak(ctx context.Context, cmd SpeakCommand) error
}
