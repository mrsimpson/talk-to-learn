package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ggerganov/whisper.cpp/bindings/go/pkg/whisper"
	"s1/analysis"
)

// transcriber is one whisper.cpp model and context. WHY: single-caller, like the app's adapter —
// the context holds mutable state, so the harness drives it from one goroutine.
type transcriber struct {
	model whisper.Model
	ctx   whisper.Context
}

// WHY: no priming. F4 forbids prompting STT with the expected sentence (it biases toward the
// right answer and would hide exactly the masking S1 measures), so the context gets no prompt and
// the language is auto-detected. Token timestamps are on so the merged words carry real
// confidences rather than the -10 ms / uniform-probability defaults.
func newTranscriber(modelPath string) (*transcriber, error) {
	m, err := whisper.New(modelPath)
	if err != nil {
		return nil, fmt.Errorf("load model %s: %w", modelPath, err)
	}
	c, err := m.NewContext()
	if err != nil {
		m.Close()
		return nil, fmt.Errorf("new context for %s: %w", modelPath, err)
	}
	if err := c.SetLanguage("auto"); err != nil {
		m.Close()
		return nil, fmt.Errorf("set language: %w", err)
	}
	c.SetVAD(false)
	c.SetTokenTimestamps(true)
	return &transcriber{model: m, ctx: c}, nil
}

func (t *transcriber) transcribe(ctx context.Context, samples []float32) (analysis.Transcription, error) {
	if err := ctx.Err(); err != nil {
		return analysis.Transcription{}, err
	}
	if len(samples) == 0 {
		return analysis.Transcription{}, errors.New("empty audio")
	}
	if err := t.ctx.Process(samples, nil, nil, nil); err != nil {
		return analysis.Transcription{}, fmt.Errorf("transcribe: %w", err)
	}
	var text strings.Builder
	var words []analysis.Word
	for {
		seg, err := t.ctx.NextSegment()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return analysis.Transcription{}, fmt.Errorf("next segment: %w", err)
		}
		if text.Len() > 0 {
			text.WriteByte(' ')
		}
		text.WriteString(strings.TrimSpace(seg.Text))
		// WHY: the same merge the app's adapter was judged on — a token with a leading space
		// starts a word, a piece without one extends it, special tokens never reach the output,
		// and a word's confidence is the minimum of its pieces (the weakest link).
		for _, tok := range seg.Tokens {
			if !t.ctx.IsText(tok) {
				continue
			}
			piece := strings.TrimSpace(tok.Text)
			if piece == "" {
				continue
			}
			if len(words) == 0 || strings.HasPrefix(tok.Text, " ") {
				words = append(words, analysis.Word{Text: piece, Confidence: tok.P})
			} else {
				last := &words[len(words)-1]
				last.Text += piece
				if tok.P < last.Confidence {
					last.Confidence = tok.P
				}
			}
		}
	}
	return analysis.Transcription{Text: strings.TrimSpace(text.String()), Words: words}, nil
}

func (t *transcriber) close() error { return t.model.Close() }
