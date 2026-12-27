package anthropic

import (
	"github.com/mrsimpson/talk-to-learn/app/llmtutor/prompting"
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WHY: the Messages API takes the system prompt as a top-level field, never as a message, and
// requires max_tokens. No sampling parameter is sent: API version 2026-10-21 removed temperature,
// top_p and top_k and answers a request that carries one with a 400 on every model. The output
// config is always sent, because it carries the schema the API compiles into a grammar.
type messagesRequest struct {
	Model     string       `json:"model"`
	MaxTokens int          `json:"max_tokens"`
	System    string       `json:"system"`
	Messages  []message    `json:"messages"`
	Output    outputConfig `json:"output_config"`
}

// WHY: effort is the opposite of the format — omitempty keeps it off the wire when nothing is
// configured, so the API's own default stays in charge, as with the OpenAI adapter's knob.
type outputConfig struct {
	Effort string       `json:"effort,omitempty"`
	Format outputFormat `json:"format"`
}

type outputFormat struct {
	Type   string                `json:"type"`
	Schema *prompting.SchemaNode `json:"schema"`
}

// WHY: only the fields this contract reads are declared; ids, usage and vendor extras ride along
// in the response and are ignored. A response's content is an array of typed blocks, and only a
// text block carries the answer — thinking blocks are not part of it.
type messagesResponse struct {
	Content    []contentBlock `json:"content"`
	StopReason string         `json:"stop_reason"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
