package openai

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WHY: D7 demands temperature 0, so the field is always marshalled — a plain float64 without
// omitempty sends it even as 0, while an omitted field would fall back to the server's default.
// The reasoning effort is the opposite: omitempty keeps the field off the wire when nothing is
// configured, so the server's own default stays in charge. The response format is always sent:
// the server enforces the verdict schema with grammar-constrained decoding, so the model cannot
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
	Name   string       `json:"name"`
	Strict bool         `json:"strict"`
	Schema objectSchema `json:"schema"`
}

type objectSchema struct {
	Type       string               `json:"type"`
	Properties map[string]fieldSpec `json:"properties"`
	Required   []string             `json:"required"`
	Additional bool                 `json:"additionalProperties"`
}

type fieldSpec struct {
	Type string   `json:"type"`
	Enum []string `json:"enum,omitempty"`
}

// WHY: the answer schema the machine consumes — verdict (the only two values the machine knows),
// target (the sentence to repeat, empty when correct), reply (the tutor's message). Strict, all
// required, no extra keys: the grammar enforces exactly this shape, so extraction never has to
// guess. One schema serves the scenario turn and the judge alike — the judge simply answers with
// an empty target, which the machine ignores.
var verdictFormat = responseFormat{
	Type: "json_schema",
	JSONSchema: jsonSchema{
		Name:   "verdict",
		Strict: true,
		Schema: objectSchema{
			Type: "object",
			Properties: map[string]fieldSpec{
				"verdict": {Type: "string", Enum: []string{"correct", "wrong"}},
				"target":  {Type: "string"},
				"reply":   {Type: "string"},
			},
			Required:   []string{"verdict", "target", "reply"},
			Additional: false,
		},
	},
}

type chatChoice struct {
	Message chatMessage `json:"message"`
}

// WHY: reasoning_content and other vendor fields ride along in the response but are not part of
// this contract, so the decoder never declares them and simply ignores them.
type chatResponse struct {
	Choices []chatChoice `json:"choices"`
}
