package speech

import "context"

// WHY: the layer of a text. The session names it, and the voice decides from it and from the mode
// the learner chose what reaches the air.
type Content string

const (
	ContentFeedback Content = "feedback"
	ContentScenario Content = "scenario"
	ContentPartner  Content = "partner"
	ContentPractice Content = "practice"
)

// WHY: cleaning the text for speech is the voice's business, not the caller's — callers pass
// text verbatim.
type SpeakCommand struct {
	Text string
	// WHY: the language the text is written in, as an ISO 639-1 code — the voice picks the
	// speaker for it. The conductor tags it from the practice marker: the practice sentence is
	// the target language, the guidance the mother tongue. Empty takes the engine's default.
	Language string
	// WHY: empty means untagged; a mode speaks an untagged text wherever it speaks at all.
	Content Content
}

// WHY: output only — what the learner says arrives through the input contract.
type Speaker interface {
	Speak(ctx context.Context, cmd SpeakCommand) error
}
