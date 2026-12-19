package voice

import (
	"strings"
	"unicode"
)

// WHY: the output-side sentence splitter (chapter 5, ADR 0003) — a tutor utterance becomes its
// sentences so playback can start with the first one. A terminator is . ! ? followed by whitespace
// or the end: consecutive terminators ("...") and closing quotes stay with the sentence, and a
// decimal point between digits ("3.5") is not a terminator. Abbreviations ("z. B.") are not
// guarded — a split there only costs a breath, and the full rule set is M9's language pack.
func SplitSentences(text string) []string {
	runes := []rune(text)
	var sentences []string
	start := 0
	for i, r := range runes {
		if r != '.' && r != '!' && r != '?' {
			continue
		}
		// WHY: a point between digits is a decimal, not a full stop.
		if r == '.' && i > 0 && i+1 < len(runes) &&
			unicode.IsDigit(runes[i-1]) && unicode.IsDigit(runes[i+1]) {
			continue
		}
		// WHY: what follows decides — whitespace or the end closes the sentence; anything else
		// (another terminator, a closing quote) belongs to it.
		if i+1 < len(runes) && !unicode.IsSpace(runes[i+1]) {
			continue
		}
		if sentence := strings.TrimSpace(string(runes[start : i+1])); sentence != "" {
			sentences = append(sentences, sentence)
		}
		start = i + 1
	}
	if sentence := strings.TrimSpace(string(runes[start:])); sentence != "" {
		sentences = append(sentences, sentence)
	}
	return sentences
}
