package learner

import "slices"

type Rung struct {
	Level            string `json:"level"`
	MaxSentenceWords int    `json:"max_sentence_words"`
}

// WHY: the steps of practice difficulty, easiest first. The caps are judgement, not research
// (decision record 9); they are word counts, so they suit languages that separate words.
var ladder = []Rung{
	{"A1", 4}, {"A1", 5}, {"A1", 6},
	{"A2", 7}, {"A2", 8}, {"A2", 9},
	{"B1", 10}, {"B1", 11}, {"B1", 12},
	{"B2", 13}, {"B2", 15}, {"B2", 17},
	{"C1", 18}, {"C1", 20}, {"C1", 22},
	{"C2", 24}, {"C2", 26}, {"C2", 28},
}

func Ladder() []Rung {
	return slices.Clone(ladder)
}

// WHY: a stored pair need not be on the ladder, because the configuration allows any cap. The
// level is the learner's word and is kept; the cap moves to the nearest step of that level, the
// easier one on a tie. A missing level or cap counts as the default the program practises with,
// so a learner's first rung is what they already had.
func NearestRung(stored Rung) Rung {
	level, words := stored.Level, stored.MaxSentenceWords
	if level == "" {
		level = defaultLevel
	}
	if words <= 0 {
		words = defaultMaxSentenceWords
	}
	best := -1
	for i, r := range ladder {
		if r.Level != level {
			continue
		}
		if best < 0 || distance(r.MaxSentenceWords, words) < distance(ladder[best].MaxSentenceWords, words) {
			best = i
		}
	}
	if best < 0 {
		return Rung{Level: defaultLevel, MaxSentenceWords: defaultMaxSentenceWords}
	}
	return ladder[best]
}

func knownLevel(level string) bool {
	return slices.ContainsFunc(ladder, func(r Rung) bool { return r.Level == level })
}

func distance(a, b int) int {
	return max(a-b, b-a)
}
