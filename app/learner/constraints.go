package learner

const (
	// WHY: the profile carries no measured level yet, so every learner starts at the easiest
	// one — the first session begins at CEFR A1.
	defaultLevel            = "A1"
	defaultMaxSentenceWords = 6
)

// WHY: vocabulary and error patterns are copied, so profile and constraints never share memory,
// and the result's collections are never nil, so equal constraints compare equal.
func Derive(p Profile) Constraints {
	vocabulary := make([]string, len(p.KnownVocabulary))
	copy(vocabulary, p.KnownVocabulary)
	patterns := make(map[string]int, len(p.ErrorPatterns))
	for name, n := range p.ErrorPatterns {
		patterns[name] = n
	}

	return Constraints{
		Level:            defaultLevel,
		KnownVocabulary:  vocabulary,
		ErrorPatterns:    patterns,
		MaxSentenceWords: defaultMaxSentenceWords,
	}
}
