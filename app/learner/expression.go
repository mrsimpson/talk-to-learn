package learner

import (
	"slices"
	"strings"
	"unicode"
)

type Expression struct {
	Text    string `json:"text"`
	Meaning string `json:"meaning"`
	// WHY: how often it was met — in the log one entry is one meeting and leaves this empty.
	Met int `json:"met,omitempty"`
}

// WHY: the store keeps a log and the list is derived from it, like the vocabulary from the
// evidence. The same expression comes with another case, another mark at its end or another
// meaning; it stays one entry, and the newest wording wins because the learner saw it last.
// Newest first: the last conversation is what the learner looks for.
func Collect(log []Expression) []Expression {
	place := map[string]int{}
	list := []Expression{}
	for i := len(log) - 1; i >= 0; i-- {
		text := strings.TrimFunc(log[i].Text, func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune(".,;:!?…", r)
		})
		meaning := strings.TrimSpace(log[i].Meaning)
		if text == "" || meaning == "" {
			continue
		}
		key := strings.ToLower(text)
		if at, ok := place[key]; ok {
			list[at].Met++
			continue
		}
		place[key] = len(list)
		list = append(list, Expression{Text: text, Meaning: meaning, Met: 1})
	}
	return slices.Clip(list)
}
