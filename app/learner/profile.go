package learner

type Evidence struct {
	Word         string `json:"word"`
	Correct      bool   `json:"correct"`
	ErrorPattern string `json:"error_pattern,omitempty"`
}

type Profile struct {
	KnownVocabulary []string       `json:"known_vocabulary"`
	ErrorPatterns   map[string]int `json:"error_patterns"`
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
