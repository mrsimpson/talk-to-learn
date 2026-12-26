package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestStepRecordsAttempts(t *testing.T) {
	raw, err := os.ReadFile("testdata/attempts.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v struct {
		Cases []struct {
			Name string `json:"name"`
			vector
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			gotState, gotEffects := Step(c.Start, c.Input)
			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
				t.Errorf("effects = %+v, want %+v", gotEffects, c.Expected.Effects)
			}
		})
	}
}
