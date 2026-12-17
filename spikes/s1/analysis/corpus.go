package analysis

import (
	"encoding/json"
	"fmt"
	"os"
)

// Sentence is one corpus entry: what the learner says (errors included) and the same sentence
// with the error fixed. Corrected is nil for the baseline (group A) — there is no error to mask.
type Sentence struct {
	ID        string  `json:"id"`
	Spoken    string  `json:"spoken"`
	Corrected *string `json:"corrected"`
	Error     *string `json:"error"`
	Category  string  `json:"category"`
}

// Corpus is the ground truth the harness measures against.
type Corpus struct {
	Scenario  string     `json:"scenario"`
	Sentences []Sentence `json:"sentences"`
}

// LoadCorpus reads the ground truth. A corpus without sentences is an error, not an empty run.
func LoadCorpus(path string) (Corpus, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Corpus{}, fmt.Errorf("read corpus %s: %w", path, err)
	}
	var c Corpus
	if err := json.Unmarshal(raw, &c); err != nil {
		return Corpus{}, fmt.Errorf("decode corpus %s: %w", path, err)
	}
	if len(c.Sentences) == 0 {
		return Corpus{}, fmt.Errorf("corpus %s has no sentences", path)
	}
	return c, nil
}
