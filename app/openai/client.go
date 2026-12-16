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

	"github.com/mrsimpson/talk-to-learn/app/session"
)

type Config struct {
	BaseURL string
	Model   string
	APIKey  string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{}}
}

// WHY: the live model is a reasoning model that burns tokens thinking, so the prompt keeps the
// instruction short and forbids everything except the one JSON object the machine reads.
const systemPrompt = "You are a strict German tutor. Judge the learner's sentence: any grammar, " +
	"article, word-choice or meaning error makes the verdict \"wrong\". " +
	"Respond with exactly one JSON object and nothing else — no prose, no code fences: " +
	`{"verdict": "correct" or "wrong", "target": "the corrected sentence, empty when correct", ` +
	`"reply": "your short message to the learner"}`

func (c *Client) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	body, err := json.Marshal(chatRequest{
		Model: c.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: req.Transcript},
		},
		Temperature: 0,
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

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: read response: %w", err)
	}
	// WHY: the conductor publishes err.Error() verbatim into a failure event, so the message
	// must name the failure — including the HTTP status — without any guesswork.
	if resp.StatusCode != http.StatusOK {
		return session.LLMAnswer{}, fmt.Errorf("openai: chat completions returned status %d: %s",
			resp.StatusCode, strings.TrimSpace(string(raw)))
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
	answer, ok := extractAnswer(content)
	if !ok {
		return session.LLMAnswer{}, errors.New("openai: the model returned no structured verdict JSON")
	}
	return answer, nil
}

// WHY: the verdict key must be present — an object without it is not an answer, and the adapter
// never guesses one. The values themselves pass through untouched; judging them is the machine's job.
type rawAnswer struct {
	Verdict *string `json:"verdict"`
	Target  string  `json:"target"`
	Reply   string  `json:"reply"`
}

// WHY: real models wrap the answer in code fences or prose, so the adapter scans for the first
// balanced object that decodes to an answer instead of trusting the payload to be pure JSON.
func extractAnswer(content string) (session.LLMAnswer, bool) {
	for i := 0; i < len(content); {
		offset := strings.IndexByte(content[i:], '{')
		if offset < 0 {
			return session.LLMAnswer{}, false
		}
		i += offset
		end, ok := balancedObject(content, i)
		if !ok {
			// WHY: an unterminated brace keeps the depth above zero forever, so no later
			// brace can close either — there is nothing left to scan.
			return session.LLMAnswer{}, false
		}
		var raw rawAnswer
		if err := json.Unmarshal([]byte(content[i:end+1]), &raw); err == nil && raw.Verdict != nil {
			return session.LLMAnswer{Verdict: *raw.Verdict, Target: raw.Target, Reply: raw.Reply}, true
		}
		i++
	}
	return session.LLMAnswer{}, false
}

// WHY: braces and quotes inside JSON strings must not count toward the depth — a naive count
// would end the object early inside a string like "er sagt {hallo}".
func balancedObject(s string, start int) (int, bool) {
	depth, inString, escaped := 0, false, false
	for i := start; i < len(s); i++ {
		switch c := s[i]; {
		case escaped:
			escaped = false
		case c == '\\' && inString:
			escaped = true
		case c == '"':
			inString = !inString
		case inString:
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}
