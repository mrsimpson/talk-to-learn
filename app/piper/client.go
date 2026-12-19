package piper

import (
	"context"
	"errors"

	"github.com/mrsimpson/talk-to-learn/app/models"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the voice a language speaks with — the model manager's catalog names of the engine's model
// and its config. Piper discovers the config next to the model; both are verified files, because
// the manager verifies every file it places.
type Voice struct {
	Model  string
	Config string
}

type Config struct {
	// WHY: the piper executable — an absolute path; the composition root resolves it (PATH or the
	// override), so the engine never guesses where its binary lives.
	Binary string
	// WHY: if-models — the only way the engine reaches a model file, verified by checksum.
	Models models.Catalog
	// WHY: language (ISO 639-1) → voice. A language without a voice fails visibly — the tutor
	// never speaks with a guessed voice.
	Voices map[string]Voice
}

type Client struct {
	cfg Config
}

func New(cfg Config) *Client {
	return &Client{cfg: cfg}
}

func (c *Client) Synthesize(ctx context.Context, cmd voice.SynthesizeCommand) ([]byte, error) {
	// WHY: red phase — the contract is pinned; the implementation lands in the green phase.
	return nil, errors.New("piper: not implemented")
}
