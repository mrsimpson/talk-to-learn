package learner

import (
	"sort"
	"strings"
)

func Apply(p Profile, evidence []Evidence) Profile {
	known := make(map[string]struct{}, len(p.KnownVocabulary))
	folded := make(map[string]bool, len(p.KnownVocabulary))
	for _, w := range p.KnownVocabulary {
		known[w] = struct{}{}
		folded[strings.ToLower(w)] = true
	}
	patterns := make(map[string]int, len(p.ErrorPatterns))
	for name, n := range p.ErrorPatterns {
		patterns[name] = n
	}

	for _, e := range evidence {
		switch {
		case e.Correct:
			// WHY: the recognizer sets case artificially; a word already known in another
			// case is the same word.
			if !folded[strings.ToLower(e.Word)] {
				known[e.Word] = struct{}{}
				folded[strings.ToLower(e.Word)] = true
			}
		case e.ErrorPattern != "":
			patterns[e.ErrorPattern]++
		}
	}

	vocabulary := make([]string, 0, len(known))
	for w := range known {
		vocabulary = append(vocabulary, w)
	}
	sort.Strings(vocabulary)

	return Profile{
		Level:            p.Level,
		MaxSentenceWords: p.MaxSentenceWords,
		KnownVocabulary:  vocabulary,
		ErrorPatterns:    patterns,
	}
}
