package learner

import "sort"

func Apply(p Profile, evidence []Evidence) Profile {
	known := make(map[string]struct{}, len(p.KnownVocabulary))
	for _, w := range p.KnownVocabulary {
		known[w] = struct{}{}
	}
	patterns := make(map[string]int, len(p.ErrorPatterns))
	for name, n := range p.ErrorPatterns {
		patterns[name] = n
	}

	for _, e := range evidence {
		switch {
		case e.Correct:
			known[e.Word] = struct{}{}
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
