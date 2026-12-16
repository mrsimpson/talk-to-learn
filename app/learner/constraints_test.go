package learner

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/learner/api"
)

// constraintsVector is the language-neutral test vector format for Derive.
type constraintsVector struct {
	Cases []struct {
		Name     string          `json:"name"`
		Evidence []api.Evidence  `json:"evidence"`
		Expected api.Constraints `json:"expected"`
	} `json:"cases"`
}

// Default choice: the profile carries no measured level yet, so a learner
// without evidence is treated as CEFR A1 (a first session starts at the
// easiest level). The A1 difficulty target is replies of at most 6 words per
// sentence. Both are stated in the vector and checked here.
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
			profile := Apply(api.NewProfile(), c.Evidence)
			before := Apply(api.NewProfile(), c.Evidence)

			got := Derive(profile)

			if !reflect.DeepEqual(got, c.Expected) {
				t.Errorf("constraints = %+v, want %+v", got, c.Expected)
			}
			// Reproducible: the same profile gives the same constraints.
			if again := Derive(profile); !reflect.DeepEqual(got, again) {
				t.Errorf("derive is not reproducible: %+v vs %+v", got, again)
			}
			// Pure: the input profile is not modified.
			if !reflect.DeepEqual(profile, before) {
				t.Errorf("input profile was modified: %+v", profile)
			}
		})
	}
}
