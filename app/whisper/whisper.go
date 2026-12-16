package whisper

// WHY: this adapter is the one place where whisper.cpp meets the STT port; everything the
// bindings offer beyond the port (prompts, VAD internals, model variants) stays out, so the
// voice block depends on the contract and never on the engine.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ggerganov/whisper.cpp/bindings/go/pkg/whisper"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

type Client struct {
	model whisper.Model
	ctx   whisper.Context
}

// WHY: the language is "auto" because feature F1 lets the learner state the situation in the
// mother tongue or start speaking German — detection serves both. Whisper's own VAD stays off:
// endpointing is the voice block's job, and two VADs would cut sentences twice.
func New(modelPath string) (*Client, error) {
	m, err := whisper.New(modelPath)
	if err != nil {
		return nil, fmt.Errorf("whisper: load model %s: %w", modelPath, err)
	}
	c, err := m.NewContext()
	if err != nil {
		m.Close()
		return nil, fmt.Errorf("whisper: new context for %s: %w", modelPath, err)
	}
	if err := c.SetLanguage("auto"); err != nil {
		m.Close()
		return nil, fmt.Errorf("whisper: set language: %w", err)
	}
	c.SetVAD(false)
	return &Client{model: m, ctx: c}, nil
}

// WHY: Process blocks in C and cannot be cancelled mid-call; the context is checked before the
// call starts. The M3 pump cancels between sentences, which is where cancellation belongs.
func (c *Client) Transcribe(ctx context.Context, samples []float32) (voice.Transcript, error) {
	if err := ctx.Err(); err != nil {
		return voice.Transcript{}, err
	}
	if err := c.ctx.Process(samples, nil, nil, nil); err != nil {
		return voice.Transcript{}, fmt.Errorf("whisper: transcribe: %w", err)
	}
	var text strings.Builder
	words := []voice.Word{}
	for {
		seg, err := c.ctx.NextSegment()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return voice.Transcript{}, fmt.Errorf("whisper: next segment: %w", err)
		}
		if text.Len() > 0 {
			text.WriteByte(' ')
		}
		text.WriteString(strings.TrimSpace(seg.Text))
		for _, tok := range seg.Tokens {
			// WHY: the token stream carries whitespace-only and special pieces between words;
			// a word is a token with visible text, its probability is the confidence and its
			// timestamps travel with it.
			w := strings.TrimSpace(tok.Text)
			if w == "" {
				continue
			}
			words = append(words, voice.Word{
				Text:       w,
				Start:      tok.Start,
				End:        tok.End,
				Confidence: tok.P,
			})
		}
	}
	return voice.Transcript{Text: strings.TrimSpace(text.String()), Words: words}, nil
}

// WHY: the context belongs to the model and is released with it.
func (c *Client) Close() error {
	return c.model.Close()
}
