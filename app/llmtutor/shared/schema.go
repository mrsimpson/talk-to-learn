package shared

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

// WHY: an enum without an empty string, which some schema compilers refuse; a correct verdict has
// no category and says so.
const noCategory = "none"

// WHY: the categories the learner model counts; this block may not import it, so the list is
// repeated here as wire vocabulary.
var errorCategories = []string{
	noCategory, "word-choice", "missing-word", "extra-word", "word-order", "agreement", "verb-form",
	"noun-form", "function-word", "meaning", "likely-transcription", "other",
}

// WHY: the answer schema the machine consumes. verdict is the only two values the machine knows;
// guidance is the mother-tongue instruction layer (feedback + scenario); translation is the
// practice layer (the bilingual full sentence plus its word glosses). Strict, every key required,
// no extra keys anywhere: the grammar enforces exactly this shape, so extraction never has to
// guess. One schema serves the scenario turn and the judge alike — the judge answers with empty
// guidance and translation, which the machine ignores on a wrong verdict. "utterance" says whether
// the learner tried a sentence or asked something; "verdict_category" sorts after "verdict", so a
// server that writes keys in order has judged before it classifies.
func VerdictSchema(motherCode, targetCode string) *SchemaNode {
	bilingual := bilingualSchema(motherCode, targetCode)
	return &SchemaNode{
		Type: "object",
		Properties: map[string]*SchemaNode{
			"utterance":        {Type: "string", Enum: []string{"attempt", "interaction"}},
			"verdict":          {Type: "string", Enum: []string{"correct", "wrong"}},
			"verdict_category": {Type: "string", Enum: errorCategories},
			"guidance": {
				Type: "object",
				Properties: map[string]*SchemaNode{
					"feedback": bilingual,
					"scenario": bilingual,
				},
				Required:   []string{"feedback", "scenario"},
				Additional: falsePtr(),
			},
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
		Required:   []string{"utterance", "verdict", "verdict_category", "guidance", "translation"},
		Additional: falsePtr(),
	}
}
