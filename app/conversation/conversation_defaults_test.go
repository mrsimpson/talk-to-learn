package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// defaultsVector is the vector format for the default behavior: a list of named cases,
// each with the same start/input/expected shape as a single vector.
type defaultsVector struct {
	Cases []struct {
		Name     string `json:"name"`
		Start    State  `json:"start"`
		Input    Input  `json:"input"`
		Expected struct {
			State   State    `json:"state"`
			Effects []Effect `json:"effects"`
		} `json:"expected"`
	} `json:"cases"`
}

func TestUnhandledInputNeverCorruptsState(t *testing.T) {
	raw, err := os.ReadFile("testdata/unhandled_inputs_keep_state.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v defaultsVector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			// The state stays exactly as it was.
			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			// No effects: the empty list, which is what the vector format says.
			if !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
				t.Errorf("effects = %#v, want %#v", gotEffects, c.Expected.Effects)
			}

			// Pure: the input state is not modified.
			if !reflect.DeepEqual(start, c.Start) {
				t.Errorf("input state was modified: %+v", start)
			}
		})
	}
}
