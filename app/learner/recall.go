package learner

import (
	"strings"
	"unicode"
)

// WHY: judgement, not research (decision record 9): four known words in five make the fifth
// something a learner can reach for.
const recallPercent = 80

// WHY: surrounding punctuation is the recognizer's and the model's convention, never part of the
// word; a token of punctuation alone is no word.
func Words(sentence string) []string {
	var words []string
	for _, token := range strings.Fields(sentence) {
		word := strings.TrimFunc(token, func(r rune) bool {
			return unicode.IsPunct(r) || unicode.IsSymbol(r)
		})
		if word != "" {
			words = append(words, word)
		}
	}
	return words
}

func Recallable(sentence string, known []string) bool {
	in := make(map[string]bool, len(known))
	for _, w := range known {
		in[strings.ToLower(w)] = true
	}
	words := Words(sentence)
	hits := 0
	for _, w := range words {
		if in[strings.ToLower(w)] {
			hits++
		}
	}
	return len(words) > 0 && hits*100 >= len(words)*recallPercent
}
