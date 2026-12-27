package prompting

// WHY: the answer schema is recursive — guidance and translation are nested objects and
// translation.parts is an array of nested objects — so a node carries its own properties, items
// and required list. Additional is a pointer so "false" can be marshalled (strict mode demands
// additionalProperties:false at every object) while "absent" stays omitted elsewhere.
type SchemaNode struct {
	Type       string                 `json:"type"`
	Enum       []string               `json:"enum,omitempty"`
	Properties map[string]*SchemaNode `json:"properties,omitempty"`
	Required   []string               `json:"required,omitempty"`
	Additional *bool                  `json:"additionalProperties,omitempty"`
	Items      *SchemaNode            `json:"items,omitempty"`
}

func falsePtr() *bool { f := false; return &f }

// WHY: every text field of the answer is the same bilingual object — one string per language of
// the locked pair — so the format is symmetric and the model grasps it faster (user decision).
// The language keys are the configured ISO codes, never a hardcoded "en"/"de": language is data
// (qg-i18n), and a language pack changes the pair without changing the schema's shape.
func bilingualSchema(motherCode, targetCode string) *SchemaNode {
	return &SchemaNode{
		Type: "object",
		Properties: map[string]*SchemaNode{
			motherCode: {Type: "string"},
			targetCode: {Type: "string"},
		},
		Required:   []string{motherCode, targetCode},
		Additional: falsePtr(),
	}
}

// WHY: the answer schema the machine consumes. verdict is the only two values the machine knows;
// guidance is the mother-tongue instruction layer (feedback + scenario); partner is the line of the
// role the tutor plays; translation is the
// practice layer (the bilingual full sentence plus its word glosses). Strict, every key required,
// no extra keys anywhere: the grammar enforces exactly this shape, so extraction never has to
// guess. One schema serves the scenario turn and the judge alike — the judge answers with empty
// guidance and translation, which the machine ignores on a wrong verdict.
func VerdictSchema(motherCode, targetCode string) *SchemaNode {
	bilingual := bilingualSchema(motherCode, targetCode)
	return &SchemaNode{
		Type: "object",
		Properties: map[string]*SchemaNode{
			"verdict": {Type: "string", Enum: []string{"correct", "wrong"}},
			"guidance": {
				Type: "object",
				Properties: map[string]*SchemaNode{
					"feedback": bilingual,
					"scenario": bilingual,
				},
				Required:   []string{"feedback", "scenario"},
				Additional: falsePtr(),
			},
			"partner": bilingual,
			"translation": {
				Type: "object",
				Properties: map[string]*SchemaNode{
					"full": bilingual,
					"parts": &SchemaNode{
						Type:  "array",
						Items: bilingual,
					},
				},
				Required:   []string{"full", "parts"},
				Additional: falsePtr(),
			},
		},
		Required:   []string{"verdict", "guidance", "partner", "translation"},
		Additional: falsePtr(),
	}
}
