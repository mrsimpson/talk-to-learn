package learner

import "strings"

const (
	// WHY: the profile carries no measured level yet, so every learner starts at the easiest
	// one — the first session begins at CEFR A1.
	defaultLevel            = "A1"
	defaultMaxSentenceWords = 6
)

// WHY: a sentence ends where a pause follows the mark, so "3.50" and "z.B." stay whole.
func longestSentence(text string) int {
	longest, words := 0, 0
	for _, w := range strings.Fields(text) {
		words++
		longest = max(longest, words)
		if strings.ContainsAny(w[len(w)-1:], ".!?") {
			words = 0
		}
	}
	return longest
}

// WHY: the adaptation loop's length trigger lives with the capability model, because the
// difficulty target is the model's: a text exceeds the target exactly when its longest sentence
// is above the derived max: a partner may greet and then ask. The cap is inclusive (a sentence AT the max fits) and an empty sentence
// never exceeds — nothing to say is not too hard. Vocabulary is deliberately not part of this
// check: an empty profile would make every word unknown and regenerate every reply (the
// cold-start death spiral), so vocabulary steers the prompt, never this gate.
func ExceedsDifficultyTarget(text string, c Constraints) bool {
	return longestSentence(text) > c.MaxSentenceWords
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
