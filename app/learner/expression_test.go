package learner

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestCollectDerivesTheListFromTheLog(t *testing.T) {
	raw, err := os.ReadFile("testdata/expressions.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var cases []struct {
		Name string       `json:"name"`
		Log  []Expression `json:"log"`
		Want []Expression `json:"want"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("test vector has no cases")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if got := Collect(c.Log); !reflect.DeepEqual(got, c.Want) {
				t.Errorf("Collect = %+v, want %+v", got, c.Want)
			}
		})
	}
}
