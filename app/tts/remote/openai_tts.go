package remote

import (
	"context"
	"errors"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the compile pin — the adapter must satisfy the port, or the tree fails here and not at a
// call site.
var _ voice.TTS = (*OpenAI)(nil)

type OpenAI struct{ cfg Config }

func NewOpenAI(cfg Config) *OpenAI { return &OpenAI{cfg: cfg} }

func (c *OpenAI) Synthesize(context.Context, voice.SynthesizeCommand) ([]byte, error) {
	return nil, errors.New("openai-tts: not implemented")
}
