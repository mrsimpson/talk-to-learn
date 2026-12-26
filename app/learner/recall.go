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

// WHY: the one definition of a known word, shared by the recall decision and the words a cue names.
// A repeated word is listed each time, so it weighs as often as it has to be said.
func unknownWords(words, known []string) []string {
	in := make(map[string]bool, len(known))
	for _, w := range known {
		in[strings.ToLower(w)] = true
	}
	var unknown []string
	for _, w := range words {
		if !in[strings.ToLower(w)] {
			unknown = append(unknown, w)
		}
	}
	return unknown
}

// WHY: nobody can recall a word never met, so a sentence asked from memory names these, each once
// and as it stands in the sentence.
func Unknown(sentence string, known []string) []string {
	named := map[string]bool{}
	var out []string
	for _, w := range unknownWords(Words(sentence), known) {
		if low := strings.ToLower(w); !named[low] {
			named[low] = true
			out = append(out, w)
		}
	}
	return out
}

func Recallable(sentence string, known []string) bool {
	words := Words(sentence)
	hits := len(words) - len(unknownWords(words, known))
	return len(words) > 0 && hits*100 >= len(words)*recallPercent
}
