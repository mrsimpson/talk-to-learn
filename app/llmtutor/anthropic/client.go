package anthropic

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

// WHY: the public endpoint is the one default the adapter owns — the provider profile passes it
// explicitly, and an empty BaseURL means the same, so a hand-built Config cannot end up with a
// relative URL.
const DefaultBaseURL = "https://api.anthropic.com"

// WHY: the API version is pinned in the adapter, not configured: the request and response shapes
// this adapter speaks (no sampling parameters, output_config.format) belong to this version, and a
// version change is a code change with its tests. 2026-10-21 is the version the current docs
// show and recommend.
const apiVersion = "2026-10-21"

// WHY: max_tokens is required by the API. A verdict reply is a few hundred tokens, but a model
// that thinks spends its budget from the same limit, so the bound leaves room for it while still
// capping a runaway reply.
const maxTokens = 4096

// WHY: a verdict reply is a few hundred bytes of JSON; a body beyond this cap is a runaway or
// hostile payload, and a guessed answer from a half-read body is worse than a visible failure.
const maxResponseBody = 512 * 1024

type Config struct {
	BaseURL string
	Model   string
	APIKey  string
	// WHY: the effort knob rides output_config.effort verbatim (low, medium, high, xhigh, max) and
	// is left empty to defer to the API's default.
	ReasoningEffort string
	// WHY: the language pair is locked in as configuration (Key Decisions, 2026-12-18): the
	// prompts anchor the display names, and the schema and the decoder key the wire's bilingual
	// text fields by the ISO 639-1 codes. The composition root supplies both.
	MotherTongue       string
	TargetLanguage     string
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
	// WHY: the shared builder is wire-agnostic and leads with the system prompt; Messages wants
	// that prompt in the top-level system field and only the conversation in messages.
	var system string
	messages := make([]message, 0, len(req.History)+1)
	for _, m := range shared.BuildMessages(pair, c.cfg.ScenarioPrompt, req) {
		if m.Role == "system" {
			system = m.Content
			continue
		}
		messages = append(messages, message{Role: m.Role, Content: m.Content})
	}
	body, err := json.Marshal(messagesRequest{
		Model:     c.cfg.Model,
		MaxTokens: maxTokens,
		System:    system,
		Messages:  messages,
		Output: outputConfig{
			Effort: c.cfg.ReasoningEffort,
			Format: outputFormat{
				Type:   "json_schema",
				Schema: shared.VerdictSchema(pair.MotherTongueCode, pair.TargetLanguageCode),
			},
		},
	})
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("anthropic: encode request: %w", err)
	}

	base := c.cfg.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	endpoint := strings.TrimRight(base, "/") + "/v1/messages"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("anthropic: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("anthropic-version", apiVersion)
	// WHY: the docs name Authorization: Bearer as the way for a direct HTTP request and x-api-key
	// as the legacy alternative, and say to send only one — so only the documented one is sent.
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		// WHY: %w keeps errors.Is(err, context.Canceled/DeadlineExceeded) true through the
		// url.Error wrapper — the session checks ctx.Err() right after a Complete error.
		return session.LLMAnswer{}, fmt.Errorf("anthropic: send request: %w", err)
	}
	defer resp.Body.Close()

	// WHY: the conductor publishes err.Error() verbatim into a failure event, so the message must
	// name the failure — including the HTTP status — while a huge proxy error page, or a body
	// that echoes the API key, must never reach the screen: only a bounded, redacted excerpt of
	// the body survives.
	if resp.StatusCode != http.StatusOK {
		return session.LLMAnswer{}, fmt.Errorf("anthropic: messages returned status %d: %s",
			resp.StatusCode, c.errorBodyExcerpt(resp.Body))
	}

	// WHY: reading one byte past the cap tells "exactly at the cap" apart from "over" without
	// draining a runaway body; a body past the cap is a half-read JSON and must fail visibly.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("anthropic: read response: %w", err)
	}
	if len(raw) > maxResponseBody {
		return session.LLMAnswer{}, fmt.Errorf("anthropic: response body exceeds %d bytes", maxResponseBody)
	}

	var msg messagesResponse
	if err := json.Unmarshal(raw, &msg); err != nil {
		return session.LLMAnswer{}, fmt.Errorf("anthropic: decode response: %w", err)
	}
	// WHY: the docs say to parse structured output only when the stop reason is end_turn — a
	// refusal or the max_tokens limit can end a reply that does not match the schema, and a
	// refusal's text can merely look like an answer. Anything else fails visibly with its reason.
	if msg.StopReason != "end_turn" {
		return session.LLMAnswer{}, fmt.Errorf("anthropic: the reply ended with stop_reason %q, not end_turn", msg.StopReason)
	}

	content := firstText(msg.Content)
	if content == "" {
		return session.LLMAnswer{}, errors.New("anthropic: the model returned no text content")
	}
	// WHY: no fallback — the API compiles the schema into a grammar, so a conforming answer is the
	// only valid outcome; a reply the shared parser cannot read is a visible error, never
	// re-read by a lenient path.
	answer, ok := shared.ExtractAnswer(pair, content)
	if !ok {
		return session.LLMAnswer{}, errors.New("anthropic: the model returned no structured verdict JSON")
	}
	return answer, nil
}

// WHY: the answer lives in the first text block; thinking blocks (models that think) come before
// it and are not part of the answer, so they are skipped by type, never scanned for JSON.
func firstText(blocks []contentBlock) string {
	for _, b := range blocks {
		if b.Type == "text" {
			return strings.TrimSpace(b.Text)
		}
	}
	return ""
}

func (c *Client) errorBodyExcerpt(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, shared.ExcerptWindow(c.cfg.APIKey)))
	return shared.RedactExcerpt(raw, c.cfg.APIKey)
}
