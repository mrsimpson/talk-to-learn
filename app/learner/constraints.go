package learner

import (
	"github.com/mrsimpson/talk-to-learn/app/learner/api"
)

const (
	// defaultLevel is the CEFR level of a learner whose level is not measured yet.
	// The profile carries no level, so every learner starts at the easiest one.
	defaultLevel = "A1"
	// defaultMaxSentenceWords is the difficulty target of defaultLevel:
	// replies of at most this many words per sentence.
	defaultMaxSentenceWords = 6
)

// Derive returns the constraints for the next reply to a learner with profile p.
// The level and difficulty target are the A1 defaults until later cycles measure a level.
// Vocabulary and error patterns are copied, so profile and constraints do not share memory.
// The input profile is not modified. The result's collections are never nil.
func Derive(p api.Profile) api.Constraints {
	vocabulary := make([]string, len(p.KnownVocabulary))
	copy(vocabulary, p.KnownVocabulary)
	patterns := make(map[string]int, len(p.ErrorPatterns))
	for name, n := range p.ErrorPatterns {
		patterns[name] = n
	}

	return api.Constraints{
		Level:            defaultLevel,
		KnownVocabulary:  vocabulary,
		ErrorPatterns:    patterns,
		MaxSentenceWords: defaultMaxSentenceWords,
	}
}
