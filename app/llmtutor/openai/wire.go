package openai

import (
	"github.com/mrsimpson/talk-to-learn/app/llmtutor/prompting"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WHY: D7 demands temperature 0, so the field is always marshalled — a plain float64 without
// omitempty sends it even as 0, while an omitted field would fall back to the server's default.
// The reasoning effort is the opposite: omitempty keeps the field off the wire when nothing is
// configured, so the server's own default stays in charge. The response format is always sent:
// the server enforces the answer schema with grammar-constrained decoding, so the model cannot
// drift into prose (the user's live-run-5 fix).
type chatRequest struct {
	Model           string         `json:"model"`
	Messages        []chatMessage  `json:"messages"`
	Temperature     float64        `json:"temperature"`
	ReasoningEffort string         `json:"reasoning_effort,omitempty"`
	ResponseFormat  responseFormat `json:"response_format"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type jsonSchema struct {
	Name   string                `json:"name"`
	Strict bool                  `json:"strict"`
	Schema *prompting.SchemaNode `json:"schema"`
}

type chatChoice struct {
	Message chatMessage `json:"message"`
}

// WHY: reasoning_content and other vendor fields ride along in the response but are not part of
// this contract, so the decoder never declares them and simply ignores them.
type chatResponse struct {
	Choices []chatChoice `json:"choices"`
}
