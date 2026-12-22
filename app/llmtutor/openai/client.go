package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/shared"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

type Config struct {
	BaseURL string
	Model   string
	APIKey  string
	// WHY: the S2-lite probes showed reasoning volume dominates the turn's latency; the effort
	// knob is passed through verbatim and left empty to defer to the server's default.
	ReasoningEffort string
	// WHY: the language pair is locked in as configuration (Key Decisions, 2026-12-18): the
	// prompts anchor it — the model must know the learner's mother tongue (F1) and the target
	// language it teaches. The composition root supplies both as display names.
	MotherTongue   string
	TargetLanguage string
	// WHY: the wire's bilingual text fields are keyed by ISO 639-1 code, not display name — the
	// schema and the decoder must agree on the keys, and a code is the stable identifier (the
	// prompt keeps the display name, which reads better to the model). The composition root
	// translates display names into these codes; a pack that changes the pair changes both.
	MotherTongueCode   string
	TargetLanguageCode string
	// WHY: the learner-tuned scenario prompt (TUTOR_PROMPT_FILE); empty renders the built-in
	// prompt, so the zero-configuration behaviour is untouched. The template is validated at
	// startup by the composition root — the adapter renders what it is given.
	ScenarioPrompt string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{}}
}

// WHY: a verdict reply is a few hundred bytes of JSON; a body beyond this cap is a runaway or
// hostile payload, and a guessed answer from a half-read body is worse than a visible failure.
const maxResponseBody = 512 * 1024

func (c *Client) pair() shared.Pair {
	return shared.Pair{
		MotherTongue:       c.cfg.MotherTongue,
		TargetLanguage:     c.cfg.TargetLanguage,
		MotherTongueCode:   c.cfg.MotherTongueCode,
		TargetLanguageCode: c.cfg.TargetLanguageCode,
	}
}

func (c *Client) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	pair := c.pair()
	messages := make([]chatMessage, 0, len(req.History)+2)
	for _, m := range shared.BuildMessages(pair, c.cfg.ScenarioPrompt, req) {
		messages = append(messages, chatMessage{Role: m.Role, Content: m.Content})
	}
	body, err := json.Marshal(chatRequest{
		Model:           c.cfg.Model,
		Messages:        messages,
		Temperature:     0,
		ReasoningEffort: c.cfg.ReasoningEffort,
		ResponseFormat: responseFormat{
			Type:       "json_schema",
			JSONSchema: jsonSchema{Name: "answer", Strict: true, Schema: shared.VerdictSchema(pair.MotherTongueCode, pair.TargetLanguageCode)},
		},
	})
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: encode request: %w", err)
	}

	endpoint := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		// WHY: %w keeps errors.Is(err, context.Canceled/DeadlineExceeded) true through the
		// url.Error wrapper — the session checks ctx.Err() right after a Complete error.
		return session.LLMAnswer{}, fmt.Errorf("openai: send request: %w", err)
	}
	defer resp.Body.Close()

	// WHY: the conductor publishes err.Error() verbatim into a failure event, so the message
	// must name the failure — including the HTTP status — while a huge proxy error page must
	// never reach the screen: only a bounded excerpt of the body survives.
	if resp.StatusCode != http.StatusOK {
		return session.LLMAnswer{}, fmt.Errorf("openai: chat completions returned status %d: %s",
			resp.StatusCode, c.errorBodyExcerpt(resp.Body))
	}

	// WHY: reading one byte past the cap tells "exactly at the cap" apart from "over" without
	// draining a runaway body; a body past the cap is a half-read JSON and must fail visibly.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: read response: %w", err)
	}
	if len(raw) > maxResponseBody {
		return session.LLMAnswer{}, fmt.Errorf("openai: response body exceeds %d bytes", maxResponseBody)
	}

	var chat chatResponse
	if err := json.Unmarshal(raw, &chat); err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: decode response: %w", err)
	}
	if len(chat.Choices) == 0 {
		return session.LLMAnswer{}, errors.New("openai: response carries no choices")
	}

	content := strings.TrimSpace(chat.Choices[0].Message.Content)
	if content == "" {
		return session.LLMAnswer{}, errors.New("openai: the model returned empty content")
	}
	answer, ok := shared.ExtractAnswer(pair, content)
	if !ok {
		return session.LLMAnswer{}, errors.New("openai: the model returned no structured verdict JSON")
	}
	return answer, nil
}

func (c *Client) errorBodyExcerpt(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, shared.ExcerptWindow(c.cfg.APIKey)))
	return shared.RedactExcerpt(raw, c.cfg.APIKey)
}
