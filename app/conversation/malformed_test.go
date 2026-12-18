package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// WHY: an answer is malformed when its verdict is unknown or empty, or when it is wrong without
// a target that has repeatable words — unguarded, the correction loop would end on silence or on
// "?!". The fallback ends the request cycle: listening, guidance only, never correcting, never
// stuck in awaiting-llm (ADR 0006).

func TestMalformedAnswerFallsBackToSpeakingTheGuidance(t *testing.T) {
	raw, err := os.ReadFile("testdata/malformed_answer_fallback.json")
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
			// WHY: the target must carry no repeatable words so the case really is malformed —
			// without the guard it would enter correcting.
			if c.Start != (State{Mode: ModeAwaitingLLM}) {
				t.Fatalf("vector start = %+v, want mode %q", c.Start, ModeAwaitingLLM)
			}
			if c.Input.Kind != KindLLMAnswer {
				t.Fatalf("vector input kind = %q, want %q", c.Input.Kind, KindLLMAnswer)
			}
			switch c.Input.Answer.Verdict {
			case "correct":
				t.Fatalf("vector uses verdict %q, which is out of scope for this cycle", c.Input.Answer.Verdict)
			case VerdictWrong:
				if hasContent(c.Input.Answer.Target) {
					t.Fatalf("vector wrong verdict target %q has repeatable words, want a target with none", c.Input.Answer.Target)
				}
			}
			if c.Expected.State != New() {
				t.Fatalf("vector expected state = %+v, want %+v", c.Expected.State, New())
			}
			// WHY: the fallback speaks the mother-tongue guidance (feedback, then scenario,
			// each only when non-empty) and nothing else — no target, no verdict.
			wantEffects := guidanceEffects(c.Input.Answer)
			if !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %#v, want %#v", c.Expected.Effects, wantEffects)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
				t.Errorf("effects = %#v, want %#v", gotEffects, c.Expected.Effects)
			}

			againState, againEffects := Step(start, c.Input)
			if !reflect.DeepEqual(gotState, againState) || !reflect.DeepEqual(gotEffects, againEffects) {
				t.Errorf("step is not reproducible: %+v %+v vs %+v %+v", gotState, gotEffects, againState, againEffects)
			}
			if !reflect.DeepEqual(start, c.Start) {
				t.Errorf("input state was modified: %+v", start)
			}
		})
	}
}
