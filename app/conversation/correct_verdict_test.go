package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// WHY: there is no "replying" mode — speaking is an effect the session executes — so a correct
// verdict ends the request cycle at once, and in correcting the LLM cannot end or change the
// loop with any verdict (ADR 0006).

func loadDefaultsVector(t *testing.T, file string) defaultsVector {
	t.Helper()
	raw, err := os.ReadFile(file)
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
	return v
}

func TestCorrectVerdictEndsTheRequestCycleWithTheReply(t *testing.T) {
	v := loadDefaultsVector(t, "testdata/correct_verdict_ends_request_cycle.json")

	var withTarget, withEmptyGuidance bool
	for _, c := range v.Cases {
		if c.Input.Answer.Target != "" {
			withTarget = true
		}
		if c.Input.Answer.Feedback == "" && c.Input.Answer.Scenario == "" {
			withEmptyGuidance = true
		}
	}
	if !withTarget {
		t.Fatal("vector has no correct case with a non-empty target; the next sentence must be proven spoken")
	}
	if !withEmptyGuidance {
		t.Fatal("vector has no correct case with empty guidance")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Start != (State{Mode: ModeAwaitingLLM}) {
				t.Fatalf("vector start = %+v, want mode %q", c.Start, ModeAwaitingLLM)
			}
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictCorrect {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictCorrect)
			}
			// WHY: the expected result must NOT be the stuck default (awaiting-llm, no
			// effects) — that is exactly the regression this vector guards against.
			if c.Expected.State == c.Start {
				t.Fatalf("vector expected state = %+v is the stuck default, want %+v", c.Expected.State, New())
			}
			if c.Expected.State != New() {
				t.Fatalf("vector expected state = %+v, want %+v", c.Expected.State, New())
			}
			// WHY: a correct verdict speaks the guidance and then the next sentence — the
			// target when present, marked practice — and stays in listening.
			wantEffects := guidanceEffects(c.Input.Answer)
			if c.Input.Answer.Partner != "" {
				wantEffects = append(wantEffects, Effect{Kind: EffectSpeak, Text: c.Input.Answer.Partner, Content: SpeakPartner})
			}
			if c.Input.Answer.Target != "" {
				wantEffects = append(wantEffects, Effect{Kind: EffectSpeak, Text: c.Input.Answer.Target, Content: SpeakPractice})
			}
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

func TestCorrectVerdictCannotEndOrChangeTheLoop(t *testing.T) {
	v := loadDefaultsVector(t, "testdata/correct_verdict_cannot_end_the_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Start.Mode != ModeCorrecting || c.Start.Expected == "" {
				t.Fatalf("vector start = %+v, want mode %q with a non-empty expected sentence", c.Start, ModeCorrecting)
			}
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictCorrect {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictCorrect)
			}
			if c.Input.Answer.Feedback == "" || c.Input.Answer.Target == "" {
				t.Fatalf("vector answer = %+v, want a non-empty feedback and target", c.Input.Answer)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if gotState != c.Start {
				t.Errorf("state = %+v, want the start state %+v", gotState, c.Start)
			}
			if !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
				t.Errorf("effects = %#v, want %#v", gotEffects, c.Expected.Effects)
			}

			if !reflect.DeepEqual(start, c.Start) {
				t.Errorf("input state was modified: %+v", start)
			}
		})
	}
}
