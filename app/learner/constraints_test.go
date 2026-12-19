package learner

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type constraintsVector struct {
	Cases []struct {
		Name     string      `json:"name"`
		Profile  Profile     `json:"profile"`
		Evidence []Evidence  `json:"evidence"`
		Expected Constraints `json:"expected"`
	} `json:"cases"`
}

// WHY: without measured evidence a learner is treated as CEFR A1 — a first session starts at
// the easiest level; the vector states and pins both defaults. A profile carrying a configured
// level and word cap (the difficulty knob) derives from them — the evidence merges into the
// profile and the configured target survives it.
func TestDeriveConstraintsFromProfile(t *testing.T) {
	raw, err := os.ReadFile("testdata/constraints_from_profile.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v constraintsVector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			profile := Apply(c.Profile, c.Evidence)
			before := Apply(c.Profile, c.Evidence)

			got := Derive(profile)

			if !reflect.DeepEqual(got, c.Expected) {
				t.Errorf("constraints = %+v, want %+v", got, c.Expected)
			}
			if again := Derive(profile); !reflect.DeepEqual(got, again) {
				t.Errorf("derive is not reproducible: %+v vs %+v", got, again)
			}
			if !reflect.DeepEqual(profile, before) {
				t.Errorf("input profile was modified: %+v", profile)
			}
		})
	}
}
