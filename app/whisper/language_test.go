package whisper

// WHY: the system operates in the configured pair only (user decision, 2026-12-18): an
// utterance whisper detects outside the pair is re-run with the target forced, and an in-pair
// detection is accepted as it is — no third-language transcript ever reaches the port. The rule
// is pure, so it is pinned without a model; the re-run mechanics are pinned by the real-model
// test in whisper_test.go.

import "testing"

func TestLanguageInPair(t *testing.T) {
	for _, tc := range []struct {
		name     string
		detected string
		in       bool
	}{
		{"the target language", "de", true},
		{"the mother tongue", "en", true},
		{"a third language", "fr", false},
		{"an empty detection", "", false},
		{"the wrong case", "DE", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := languageInPair(tc.detected, "en", "de"); got != tc.in {
				t.Errorf("languageInPair(%q, \"en\", \"de\") = %v, want %v", tc.detected, got, tc.in)
			}
		})
	}
}
