package openai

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
	Name   string      `json:"name"`
	Strict bool        `json:"strict"`
	Schema *schemaNode `json:"schema"`
}

// WHY: the answer schema is recursive — guidance and translation are nested objects and
// translation.parts is an array of nested objects — so a node carries its own properties, items
// and required list. Additional is a pointer so "false" can be marshalled (strict mode demands
// additionalProperties:false at every object) while "absent" stays omitted elsewhere.
type schemaNode struct {
	Type       string                 `json:"type"`
	Enum       []string               `json:"enum,omitempty"`
	Properties map[string]*schemaNode `json:"properties,omitempty"`
	Required   []string               `json:"required,omitempty"`
	Additional *bool                  `json:"additionalProperties,omitempty"`
	Items      *schemaNode            `json:"items,omitempty"`
}

func falsePtr() *bool { f := false; return &f }

// WHY: every text field of the answer is the same bilingual object — one string per language of
// the locked pair — so the format is symmetric and the model grasps it faster (user decision).
// The language keys are the configured ISO codes, never a hardcoded "en"/"de": language is data
// (qg-i18n), and a language pack changes the pair without changing the schema's shape.
func bilingualSchema(motherCode, targetCode string) *schemaNode {
	return &schemaNode{
		Type: "object",
		Properties: map[string]*schemaNode{
			motherCode: {Type: "string"},
			targetCode: {Type: "string"},
		},
		Required:   []string{motherCode, targetCode},
		Additional: falsePtr(),
	}
}

// WHY: the answer schema the machine consumes. verdict is the only two values the machine knows;
// guidance is the mother-tongue instruction layer (feedback + scenario); translation is the
// practice layer (the bilingual full sentence plus its word glosses). Strict, every key required,
// no extra keys anywhere: the grammar enforces exactly this shape, so extraction never has to
// guess. One schema serves the scenario turn and the judge alike — the judge answers with empty
// guidance and translation, which the machine ignores on a wrong verdict.
func verdictSchema(motherCode, targetCode string) responseFormat {
	bilingual := bilingualSchema(motherCode, targetCode)
	return responseFormat{
		Type: "json_schema",
		JSONSchema: jsonSchema{
			Name:   "answer",
			Strict: true,
			Schema: &schemaNode{
				Type: "object",
				Properties: map[string]*schemaNode{
					"verdict": {Type: "string", Enum: []string{"correct", "wrong"}},
					"guidance": {
						Type: "object",
						Properties: map[string]*schemaNode{
							"feedback": bilingual,
							"scenario": bilingual,
						},
						Required:   []string{"feedback", "scenario"},
						Additional: falsePtr(),
					},
					"translation": {
						Type: "object",
						Properties: map[string]*schemaNode{
							"full": bilingual,
							"parts": &schemaNode{
								Type:  "array",
								Items: bilingual,
							},
						},
						Required:   []string{"full", "parts"},
						Additional: falsePtr(),
					},
				},
				Required:   []string{"verdict", "guidance", "translation"},
				Additional: falsePtr(),
			},
		},
	}
}

type chatChoice struct {
	Message chatMessage `json:"message"`
}

// WHY: reasoning_content and other vendor fields ride along in the response but are not part of
// this contract, so the decoder never declares them and simply ignores them.
type chatResponse struct {
	Choices []chatChoice `json:"choices"`
}
