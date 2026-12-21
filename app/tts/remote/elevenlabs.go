package remote

import (
	"context"
	"errors"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the compile pin — the adapter must satisfy the port, or the tree fails here and not at a
// call site.
var _ voice.TTS = (*ElevenLabs)(nil)

type Config struct {
	// WHY: the provider's key — sent in the provider's own header, redacted from every error.
	APIKey string
	// WHY: the provider's base URL; empty takes the documented default of the adapter.
	BaseURL string
	// WHY: the synthesis model; empty takes the adapter's default.
	Model string
	// WHY: language (ISO 639-1) → the provider's voice id. A language without a voice fails
	// visibly — the tutor never speaks with a guessed voice.
	Voices map[string]string
}

type ElevenLabs struct{ cfg Config }

func NewElevenLabs(cfg Config) *ElevenLabs { return &ElevenLabs{cfg: cfg} }

func (c *ElevenLabs) Synthesize(context.Context, voice.SynthesizeCommand) ([]byte, error) {
	return nil, errors.New("elevenlabs: not implemented")
}
