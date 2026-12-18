package learner

import (
	"encoding/json"
	"os"
	"testing"
)

type difficultyVector struct {
	Cases []struct {
		Name             string `json:"name"`
		Sentence         string `json:"sentence"`
		MaxSentenceWords int    `json:"max_sentence_words"`
		Exceeds          bool   `json:"exceeds"`
	} `json:"cases"`
}

// WHY: the adaptation loop's length trigger — a sentence exceeds the difficulty target exactly
// when its word count is above the derived max. The cap is inclusive (a sentence AT the max
// fits), an empty sentence never exceeds (nothing to say is not too hard), and attached
// punctuation does not split a word. Vocabulary is deliberately not part of this check: an
// empty profile would make every word unknown and regenerate every reply (the cold-start death
// spiral) — vocabulary steers the prompt, never the gate.
func TestExceedsDifficultyTargetBySentenceLength(t *testing.T) {
	raw, err := os.ReadFile("testdata/difficulty_target.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v difficultyVector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			constraints := Constraints{MaxSentenceWords: c.MaxSentenceWords}
			if got := ExceedsDifficultyTarget(c.Sentence, constraints); got != c.Exceeds {
				t.Errorf("ExceedsDifficultyTarget(%q, max %d) = %v, want %v", c.Sentence, c.MaxSentenceWords, got, c.Exceeds)
			}
		})
	}
}
