package conversation

import (
	"reflect"
	"testing"
)

// WHY: never a speak effect with empty text, on any path — "empty" is literally the empty
// string on every path, and a whitespace-only guidance part is spoken verbatim (the case
// defeats trimming: the machine does not rewrite the LLM's text; cleanup is the speech
// adapter's job).

func TestWrongVerdictNeverSpeaksEmptyText(t *testing.T) {
	v := loadDefaultsVector(t, "testdata/wrong_verdict_empty_reply.json")

	var withEmptyGuidance bool
	for _, c := range v.Cases {
		if c.Input.Answer.Feedback == "" && c.Input.Answer.Scenario == "" {
			withEmptyGuidance = true
		}
	}
	if !withEmptyGuidance {
		t.Fatal("vector has no wrong case with empty guidance")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Start != (State{Mode: ModeAwaitingLLM}) {
				t.Fatalf("vector start = %+v, want mode %q", c.Start, ModeAwaitingLLM)
			}
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictWrong {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictWrong)
			}
			if normalize(c.Input.Answer.Target) == "" {
				t.Fatalf("vector target = %q, want a usable target", c.Input.Answer.Target)
			}
			wantState := State{Mode: ModeCorrecting, Expected: c.Input.Answer.Target}
			if c.Expected.State != wantState {
				t.Fatalf("vector expected state = %+v, want %+v", c.Expected.State, wantState)
			}
			// WHY: the guidance (feedback, then scenario, each only when non-empty) is spoken
			// before the target, so the learner always hears the explanation first and the
			// sentence to repeat last; the target is marked practice.
			wantEffects := append(guidanceEffects(c.Input.Answer), Effect{Kind: EffectSpeak, Text: c.Input.Answer.Target, Practice: true, Content: SpeakPractice})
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
			// WHY: the invariant — no speak effect with empty text — holds in the vector and in the result.
			for _, effects := range [][]Effect{c.Expected.Effects, gotEffects} {
				for i, e := range effects {
					if e.Kind == EffectSpeak && e.Text == "" {
						t.Errorf("effect %d is a speak effect with empty text: %#v", i, effects)
					}
				}
			}

			againState, againEffects := Step(start, c.Input)
			if !reflect.DeepEqual(gotState, againState) || !reflect.DeepEqual(gotEffects, againEffects) {
				t.Errorf("step is not reproducible: %+v %+v vs %+v %+v", gotState, gotEffects, againState, againEffects)
			}
			if !reflect.DeepEqual(start, c.Start) {
				t.Errorf("input state was modified: %+v", c.Start)
			}
		})
	}
}
