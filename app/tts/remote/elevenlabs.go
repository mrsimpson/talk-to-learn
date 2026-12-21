package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the compile pin — the adapter must satisfy the port, or the tree fails here and not at a
// call site.
var _ voice.TTS = (*ElevenLabs)(nil)

const (
	elevenLabsBaseURL = "https://api.elevenlabs.io"
	// WHY: the documented default model of the Convert endpoint; it speaks many languages, which
	// the tutor needs because the practice sentence and the guidance differ in language.
	elevenLabsModel = "eleven_multilingual_v2"
	// WHY: WAV, because playback hands the bytes to afplay as a .wav file — the container piper
	// delivers. 24 kHz sits below the 44.1 kHz formats the docs gate behind the Pro tier.
	elevenLabsFormat = "wav_24000"
)

// WHY: bb-tts-remote, ElevenLabs — POST /v1/text-to-speech/{voice_id} with the key in the
// xi-api-key header and the audio bytes as the answer.
type ElevenLabs struct{ cfg Config }

func NewElevenLabs(cfg Config) *ElevenLabs { return &ElevenLabs{cfg: cfg} }

func (c *ElevenLabs) Synthesize(ctx context.Context, cmd voice.SynthesizeCommand) ([]byte, error) {
	voiceID, err := voiceFor("elevenlabs", c.cfg.Voices, cmd.Language)
	if err != nil {
		return nil, err
	}
	model := c.cfg.Model
	if model == "" {
		model = elevenLabsModel
	}
	body, err := json.Marshal(struct {
		Text    string `json:"text"`
		ModelID string `json:"model_id"`
	}{Text: cmd.Text, ModelID: model})
	if err != nil {
		return nil, fmt.Errorf("elevenlabs: encode request: %w", err)
	}
	base := c.cfg.BaseURL
	if base == "" {
		base = elevenLabsBaseURL
	}
	// WHY: the voice id comes from the environment, so it is escaped into the path segment — it
	// cannot add path parts or a query.
	endpoint := strings.TrimRight(base, "/") + "/v1/text-to-speech/" + url.PathEscape(voiceID) +
		"?output_format=" + elevenLabsFormat
	return post(ctx, "elevenlabs", endpoint, body, c.cfg.APIKey, func(r *http.Request, key string) {
		r.Header.Set("xi-api-key", key)
	})
}
