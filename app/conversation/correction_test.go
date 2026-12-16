package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestWrongVerdictEntersCorrectingModeWithTheTarget(t *testing.T) {
	raw, err := os.ReadFile("testdata/wrong_verdict_enters_correcting.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v vector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}

	// The vector speaks the vocabulary of the package: the contract names must match it.
	if v.Start.Mode != ModeAwaitingLLM {
		t.Fatalf("vector start mode = %q, want %q", v.Start.Mode, ModeAwaitingLLM)
	}
	if v.Input.Kind != KindLLMAnswer || v.Input.Answer.Verdict != VerdictWrong {
		t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", v.Input, VerdictWrong)
	}
	if v.Expected.State.Mode != ModeCorrecting {
		t.Fatalf("vector expected mode = %q, want %q", v.Expected.State.Mode, ModeCorrecting)
	}
	for _, e := range v.Expected.Effects {
		if e.Kind != EffectSpeak {
			t.Fatalf("vector effect kind = %q, want %q", e.Kind, EffectSpeak)
		}
	}
	if v.Expected.State.Expected == "" || v.Input.Answer.Target == "" {
		t.Fatal("vector must carry a non-empty target in the answer and in the expected state")
	}

	start := v.Start

	gotState, gotEffects := Step(start, v.Input)

	if !reflect.DeepEqual(gotState, v.Expected.State) {
		t.Errorf("state = %+v, want %+v", gotState, v.Expected.State)
	}
	if !reflect.DeepEqual(gotEffects, v.Expected.Effects) {
		t.Errorf("effects = %+v, want %+v", gotEffects, v.Expected.Effects)
	}

	// Reproducible: the same state and input give the same result.
	againState, againEffects := Step(start, v.Input)
	if !reflect.DeepEqual(gotState, againState) || !reflect.DeepEqual(gotEffects, againEffects) {
		t.Errorf("step is not reproducible: %+v %+v vs %+v %+v", gotState, gotEffects, againState, againEffects)
	}
	// Pure: the input state is not modified.
	if !reflect.DeepEqual(start, v.Start) {
		t.Errorf("input state was modified: %+v", start)
	}
}

func TestUnhandledInputInCorrectingModeNeverDropsTheTarget(t *testing.T) {
	raw, err := os.ReadFile("testdata/unhandled_inputs_in_correcting_mode.json")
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
			// The case must start in the new mode with a non-zero target, or it proves nothing.
			if c.Start.Mode != ModeCorrecting || c.Start.Expected == "" {
				t.Fatalf("case start = %+v, want mode %q with a non-empty expected sentence", c.Start, ModeCorrecting)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			// The state stays exactly as it was, the target included.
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
