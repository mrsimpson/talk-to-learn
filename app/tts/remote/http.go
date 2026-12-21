package remote

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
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

// WHY: the conductor echoes err.Error() into the TUI, so a non-200 body shrinks to this excerpt
// beside the status line — big enough to diagnose, small enough never to flood.
const maxErrorBodyExcerpt = 1024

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
		return nil, fmt.Errorf("%s: build request: %s", provider, redact(err.Error(), apiKey))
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
		return nil, fmt.Errorf("%s: send request: %s", provider, redact(err.Error(), apiKey))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, excerptWindow(apiKey)))
		return nil, fmt.Errorf("%s: speech returned status %d: %s", provider, resp.StatusCode, excerpt(raw, apiKey))
	}

	// WHY: one byte past the cap tells "exactly at the cap" from "over" without draining a
	// runaway body; half a sentence of audio is never played.
	audio, err := io.ReadAll(io.LimitReader(resp.Body, maxAudioBytes+1))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("%s: read audio: %w", provider, ctxErr)
		}
		return nil, fmt.Errorf("%s: read audio: %s", provider, redact(err.Error(), apiKey))
	}
	if len(audio) > maxAudioBytes {
		return nil, fmt.Errorf("%s: audio exceeds %d bytes", provider, maxAudioBytes)
	}
	if len(audio) == 0 {
		return nil, fmt.Errorf("%s: the provider returned no audio", provider)
	}
	return audio, nil
}

func redact(text, apiKey string) string {
	if apiKey == "" {
		return text
	}
	return strings.ReplaceAll(text, apiKey, "[redacted]")
}

// WHY: the window must hold a straddling key whole, plus the one-byte-past probe, so the read
// can tell a truncated body from one that ended inside the window.
func excerptWindow(apiKey string) int64 {
	return int64(maxErrorBodyExcerpt+1) + int64(len(apiKey))
}

// WHY: the excerpt is the only path an untrusted body takes onto the screen, so it sanitizes
// there in an order that defeats each leak: redact before the cut, so a key straddling the cut
// leaves no matchable fragment; cut after redaction, so the marker cannot break the cap; filter
// last, so no control rune reaches the terminal. The block may not import the LLM adapters'
// shared excerpt (no cross-engine coupling), so the same rules live here.
func excerpt(raw []byte, apiKey string) string {
	window := excerptWindow(apiKey)
	text := string(raw)
	if apiKey != "" {
		text = strings.ReplaceAll(text, apiKey, "[redacted]")
		// WHY: a read that filled the window can end inside a key; the unmatched tail is a
		// proper prefix of the key and must go too, or its first bytes would reach the screen.
		if int64(len(raw)) == window {
			for k := len(apiKey) - 1; k >= 1; k-- {
				if strings.HasSuffix(text, apiKey[:k]) {
					text = text[:len(text)-k]
					break
				}
			}
		}
	}
	truncated := len(text) > maxErrorBodyExcerpt || int64(len(raw)) == window
	cut := len(text)
	if len(text) > maxErrorBodyExcerpt {
		// WHY: the cut is a byte cut; back off to a rune boundary so no dangling lead byte
		// reaches the screen.
		cut = maxErrorBodyExcerpt
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
	}
	text = text[:cut]
	var out strings.Builder
	out.Grow(len(text))
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if (r == utf8.RuneError && size == 1) || unicode.IsControl(r) {
			out.WriteByte(' ')
		} else {
			out.WriteRune(r)
		}
		i += size
	}
	result := strings.TrimSpace(out.String())
	if truncated {
		return result + "…"
	}
	return result
}
