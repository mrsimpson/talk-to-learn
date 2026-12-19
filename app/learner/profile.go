package learner

type Evidence struct {
	Word         string `json:"word"`
	Correct      bool   `json:"correct"`
	ErrorPattern string `json:"error_pattern,omitempty"`
}

type Profile struct {
	// WHY: the configured starting difficulty — the knob until the CEFR assessment (F6) exists.
	// Empty/zero takes the derived default (A1, six words); the store seeds it, M6's database
	// will carry it, and word evidence never changes it — levels move slowly, and slowly is a
	// separate assessment, not a side effect of a demonstrated word.
	Level            string         `json:"level,omitempty"`
	MaxSentenceWords int            `json:"max_sentence_words,omitempty"`
	KnownVocabulary  []string       `json:"known_vocabulary"`
	ErrorPatterns    map[string]int `json:"error_patterns"`
}

// WHY: empty, never nil, so equal profiles compare equal (DeepEqual against the vectors).
func NewProfile() Profile {
	return Profile{
		KnownVocabulary: []string{},
		ErrorPatterns:   map[string]int{},
	}
}

type Constraints struct {
	Level            string         `json:"level"`
	KnownVocabulary  []string       `json:"known_vocabulary"`
	ErrorPatterns    map[string]int `json:"error_patterns"`
	MaxSentenceWords int            `json:"max_sentence_words"`
}
