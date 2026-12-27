package remote

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/mrsimpson/talk-to-learn/app/redaction"
)

type Config struct {
	// WHY: the provider's key — sent in the provider's own header, redacted from every error.
	APIKey string
	// WHY: the provider's base URL; empty takes the documented default of the adapter. The
	// OpenAI base carries its /v1 (the profile's endpoint does), ElevenLabs' does not.
	BaseURL string
	// WHY: the synthesis model; empty takes the adapter's default.
	Model string
	// WHY: language (ISO 639-1) → the provider's voice id. A language without a voice fails
	// visibly — the tutor never speaks with a guessed voice.
	Voices map[string]string
}

// WHY: one sentence of speech is a few hundred kilobytes at most; a body past this cap is a
// runaway answer and fails visibly instead of filling memory.
const maxAudioBytes = 32 << 20

// WHY: the voice for a language, or the visible failure the local engine gives too; the lookup
// happens before any request, so no text leaves the machine for a voice that does not exist.
func voiceFor(provider string, voices map[string]string, language string) (string, error) {
	id, ok := voices[language]
	if !ok || id == "" {
		return "", fmt.Errorf("%s: no voice configured for language %q", provider, language)
	}
	return id, nil
}

// WHY: both providers speak the same shape — a POST with a JSON body that answers audio bytes —
// so one function carries what must not differ: the status check with a redacted and bounded
// error, the capped read and the context error. The provider's own header carries the key
// (setKey), and the key never reaches an error message.
func post(ctx context.Context, provider, endpoint string, body []byte, apiKey string, setKey func(*http.Request, string)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%s: build request: %s", provider, redaction.Redact(err.Error(), apiKey))
	}
	req.Header.Set("Content-Type", "application/json")
	setKey(req, apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// WHY: %w keeps errors.Is(err, context.Canceled) true through the url.Error wrapper —
		// the speaker checks the context right after a Synthesize error. The url.Error carries
		// the URL, never a header, but the key is redacted anyway: an endpoint override may
		// embed it.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("%s: send request: %w", provider, ctxErr)
		}
		return nil, fmt.Errorf("%s: send request: %s", provider, redaction.Redact(err.Error(), apiKey))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, redaction.Window(apiKey)))
		return nil, fmt.Errorf("%s: speech returned status %d: %s", provider, resp.StatusCode, redaction.Excerpt(raw, apiKey))
	}

	// WHY: one byte past the cap tells "exactly at the cap" from "over" without draining a
	// runaway body; half a sentence of audio is never played.
	audio, err := io.ReadAll(io.LimitReader(resp.Body, maxAudioBytes+1))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("%s: read audio: %w", provider, ctxErr)
		}
		return nil, fmt.Errorf("%s: read audio: %s", provider, redaction.Redact(err.Error(), apiKey))
	}
	if len(audio) > maxAudioBytes {
		return nil, fmt.Errorf("%s: audio exceeds %d bytes", provider, maxAudioBytes)
	}
	if len(audio) == 0 {
		return nil, fmt.Errorf("%s: the provider returned no audio", provider)
	}
	return audio, nil
}
