package learner

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/learner/api"
)

// vector is the language-neutral test vector format shared by all implementations.
type vector struct {
	Evidence []api.Evidence `json:"evidence"`
	Expected struct {
		KnownVocabulary []string       `json:"known_vocabulary"`
		ErrorPatterns   map[string]int `json:"error_patterns"`
	} `json:"expected"`
}

func TestApplyEvidenceUpdatesVocabularyAndErrorPatterns(t *testing.T) {
	raw, err := os.ReadFile("testdata/evidence_vocabulary_and_errors.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v vector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}

	start := api.NewProfile()
	got := Apply(start, v.Evidence)

	if !reflect.DeepEqual(got.KnownVocabulary, v.Expected.KnownVocabulary) {
		t.Errorf("known vocabulary = %v, want %v", got.KnownVocabulary, v.Expected.KnownVocabulary)
	}
	if !reflect.DeepEqual(got.ErrorPatterns, v.Expected.ErrorPatterns) {
		t.Errorf("error patterns = %v, want %v", got.ErrorPatterns, v.Expected.ErrorPatterns)
	}

	// Reproducible: the same evidence on the same profile gives the same result.
	if again := Apply(start, v.Evidence); !reflect.DeepEqual(got, again) {
		t.Errorf("apply is not reproducible: %v vs %v", got, again)
	}
	// Pure: the input profile is not modified.
	if !reflect.DeepEqual(start, api.NewProfile()) {
		t.Errorf("input profile was modified: %v", start)
	}
}
