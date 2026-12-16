package api

// Evidence is one judged observation of the learner using a word.
// ErrorPattern names the recurring error when Correct is false.
type Evidence struct {
	Word         string `json:"word"`
	Correct      bool   `json:"correct"`
	ErrorPattern string `json:"error_pattern,omitempty"`
}

// Profile is the capability state of a learner.
// KnownVocabulary is unique and sorted; ErrorPatterns counts errors per named pattern.
type Profile struct {
	KnownVocabulary []string       `json:"known_vocabulary"`
	ErrorPatterns   map[string]int `json:"error_patterns"`
}

// NewProfile returns the profile of a learner without any evidence.
// Its collections are empty, never nil, so that equal profiles compare equal.
func NewProfile() Profile {
	return Profile{
		KnownVocabulary: []string{},
		ErrorPatterns:   map[string]int{},
	}
}
