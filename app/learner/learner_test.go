package learner

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type vector struct {
	Evidence []Evidence `json:"evidence"`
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

	start := NewProfile()
	got := Apply(start, v.Evidence)

	if !reflect.DeepEqual(got.KnownVocabulary, v.Expected.KnownVocabulary) {
		t.Errorf("known vocabulary = %v, want %v", got.KnownVocabulary, v.Expected.KnownVocabulary)
	}
	if !reflect.DeepEqual(got.ErrorPatterns, v.Expected.ErrorPatterns) {
		t.Errorf("error patterns = %v, want %v", got.ErrorPatterns, v.Expected.ErrorPatterns)
	}

	if again := Apply(start, v.Evidence); !reflect.DeepEqual(got, again) {
		t.Errorf("apply is not reproducible: %v vs %v", got, again)
	}
	if !reflect.DeepEqual(start, NewProfile()) {
		t.Errorf("input profile was modified: %v", start)
	}
}
