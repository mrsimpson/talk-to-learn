package shared

import (
	"reflect"
	"slices"
	"testing"
)

var testPair = Pair{MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}

// WHY: the new fields are optional to decode — a server that ignores the schema must still give a
// usable answer, and a missing field means "not scored", never an error.
func TestExtractAnswerReadsUtteranceAndCategory(t *testing.T) {
	for _, c := range []struct {
		name, body, utterance, category string
	}{
		{"both given", `{"verdict":"wrong","utterance":"attempt","verdict_category":"word-order"}`, "attempt", "word-order"},
		{"an interaction", `{"verdict":"correct","utterance":"interaction","verdict_category":"none"}`, "interaction", ""},
		{"both missing", `{"verdict":"correct"}`, "", ""},
		{"both null", `{"verdict":"correct","utterance":null,"verdict_category":null}`, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			answer, ok := ExtractAnswer(testPair, c.body)
			if !ok {
				t.Fatal("no answer extracted")
			}
			if answer.Utterance != c.utterance || answer.ErrorCategory != c.category {
				t.Errorf("utterance %q category %q, want %q and %q", answer.Utterance, answer.ErrorCategory, c.utterance, c.category)
			}
		})
	}
}

// WHY: strict mode demands every property to be required. The category is named after the verdict
// so that a server which writes keys in order has judged before it classifies.
func TestVerdictSchemaRequiresUtteranceAndCategory(t *testing.T) {
	s := VerdictSchema("en", "de")
	want := map[string][]string{
		"utterance": {"attempt", "interaction"},
		"verdict_category": {
			"none", "word-choice", "missing-word", "extra-word", "word-order", "agreement", "verb-form",
			"noun-form", "function-word", "meaning", "likely-transcription", "other",
		},
	}
	for key, enum := range want {
		if !slices.Contains(s.Required, key) {
			t.Errorf("required = %v, want %q in it", s.Required, key)
		}
		if node := s.Properties[key]; node == nil || !reflect.DeepEqual(node.Enum, enum) {
			t.Errorf("%s = %+v, want enum %v", key, node, enum)
		}
	}
}
