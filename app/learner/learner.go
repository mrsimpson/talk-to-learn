package learner

import (
	"sort"

	"github.com/mrsimpson/talk-to-learn/app/learner/api"
)

// Apply returns a new profile that reflects the judged evidence.
// Correct words join the known vocabulary; wrong words count towards their named error pattern.
// The input profile is not modified. The result's collections are never nil.
func Apply(p api.Profile, evidence []api.Evidence) api.Profile {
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

	return api.Profile{KnownVocabulary: vocabulary, ErrorPatterns: patterns}
}
