package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the compile pin — the adapter must satisfy the port, or the tree fails here and not at a
// call site.
var _ voice.TTS = (*OpenAI)(nil)

const (
	openAIBaseURL = "https://api.openai.com/v1"
	// WHY: the documented speech model that follows instructions and speaks many languages. The
	// docs schedule the whole Speech API for shutdown on 2027-01-06, so Config.Model is the way
	// to name a successor without a code change.
	openAIModel = "gpt-4o-mini-tts"
	// WHY: WAV, because playback hands the bytes to afplay as a .wav file — the container piper
	// delivers.
	openAIFormat = "wav"
)

// WHY: bb-tts-remote, OpenAI — POST /audio/speech with a Bearer key and the audio bytes as the
// answer.
type OpenAI struct{ cfg Config }

func NewOpenAI(cfg Config) *OpenAI { return &OpenAI{cfg: cfg} }

func (c *OpenAI) Synthesize(ctx context.Context, cmd voice.SynthesizeCommand) ([]byte, error) {
	voiceID, err := voiceFor("openai-tts", c.cfg.Voices, cmd.Language)
	if err != nil {
		return nil, err
	}
	model := c.cfg.Model
	if model == "" {
		model = openAIModel
	}
	body, err := json.Marshal(struct {
		Model          string `json:"model"`
		Input          string `json:"input"`
		Voice          string `json:"voice"`
		ResponseFormat string `json:"response_format"`
	}{Model: model, Input: cmd.Text, Voice: voiceID, ResponseFormat: openAIFormat})
	if err != nil {
		return nil, fmt.Errorf("openai-tts: encode request: %w", err)
	}
	base := c.cfg.BaseURL
	if base == "" {
		base = openAIBaseURL
	}
	return post(ctx, "openai-tts", strings.TrimRight(base, "/")+"/audio/speech", body, c.cfg.APIKey,
		func(r *http.Request, key string) { r.Header.Set("Authorization", "Bearer "+key) })
}
