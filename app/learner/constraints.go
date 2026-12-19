package learner

import "strings"

const (
	// WHY: the profile carries no measured level yet, so every learner starts at the easiest
	// one — the first session begins at CEFR A1.
	defaultLevel            = "A1"
	defaultMaxSentenceWords = 6
)

// WHY: the adaptation loop's length trigger lives with the capability model, because the
// difficulty target is the model's: a sentence exceeds the target exactly when its word count is
// above the derived max. The cap is inclusive (a sentence AT the max fits) and an empty sentence
// never exceeds — nothing to say is not too hard. Vocabulary is deliberately not part of this
// check: an empty profile would make every word unknown and regenerate every reply (the
// cold-start death spiral), so vocabulary steers the prompt, never this gate.
func ExceedsDifficultyTarget(sentence string, c Constraints) bool {
	return len(strings.Fields(sentence)) > c.MaxSentenceWords
}

// WHY: vocabulary and error patterns are copied, so profile and constraints never share memory,
// and the result's collections are never nil, so equal constraints compare equal. The level and
// the cap come from the profile when it carries them — the configured difficulty (the knob until
// F6's assessment exists) — and take the A1/six-word default otherwise.
func Derive(p Profile) Constraints {
	vocabulary := make([]string, len(p.KnownVocabulary))
	copy(vocabulary, p.KnownVocabulary)
	patterns := make(map[string]int, len(p.ErrorPatterns))
	for name, n := range p.ErrorPatterns {
		patterns[name] = n
	}

	level := defaultLevel
	if p.Level != "" {
		level = p.Level
	}
	maxWords := defaultMaxSentenceWords
	if p.MaxSentenceWords > 0 {
		maxWords = p.MaxSentenceWords
	}

	return Constraints{
		Level:            level,
		KnownVocabulary:  vocabulary,
		ErrorPatterns:    patterns,
		MaxSentenceWords: maxWords,
	}
}
