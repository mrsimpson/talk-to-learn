package conversation

import (
	"reflect"
	"testing"
)

// The machine never emits a speak effect with empty text: the conductor must not receive no-op
// speak effects, on any path. The correct verdict and the malformed fallback already drop an empty
// reply (endRequestCycle); the wrong verdict with a usable target must do the same.
//
// Decided here:
//   - A wrong answer with a usable target and the reply "" enters correcting as before, and the
//     effects are exactly [speak(target)]: one effect, no speak("").
//   - "Empty" is literally the empty string, the same test endRequestCycle applies. A
//     whitespace-only reply is spoken verbatim (pinned in the vector): one definition of empty on
//     every path, and the machine does not rewrite the LLM's text. Trimming is the speech
//     adapter's job.
//   - The invariant (no speak effect with empty text) is checked over every case of the vector.
//
// Not pinned here: the empty-text rule for the other paths beyond what their own vectors pin.

func TestWrongVerdictNeverSpeaksEmptyText(t *testing.T) {
	v := loadDefaultsVector(t, "testdata/wrong_verdict_empty_reply.json")

	var withEmptyReply bool
	for _, c := range v.Cases {
		if c.Input.Answer.Reply == "" {
			withEmptyReply = true
		}
	}
	if !withEmptyReply {
		t.Fatal("vector has no wrong case with an empty reply")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// Vector sanity: a wrong llm-answer with a usable target in awaiting-llm.
			if c.Start != (State{Mode: ModeAwaitingLLM}) {
				t.Fatalf("vector start = %+v, want mode %q", c.Start, ModeAwaitingLLM)
			}
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictWrong {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictWrong)
			}
			if normalize(c.Input.Answer.Target) == "" {
				t.Fatalf("vector target = %q, want a usable target", c.Input.Answer.Target)
			}
			// Vector sanity: the state is correcting with the target, whatever the reply.
			wantState := State{Mode: ModeCorrecting, Expected: c.Input.Answer.Target}
			if c.Expected.State != wantState {
				t.Fatalf("vector expected state = %+v, want %+v", c.Expected.State, wantState)
			}
			// Vector sanity: the reply is spoken first unless it is the empty string; the target
			// is always spoken last.
			wantEffects := []Effect{{Kind: EffectSpeak, Text: c.Input.Answer.Target}}
			if c.Input.Answer.Reply != "" {
				wantEffects = []Effect{
					{Kind: EffectSpeak, Text: c.Input.Answer.Reply},
					{Kind: EffectSpeak, Text: c.Input.Answer.Target},
				}
			}
			if !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %#v, want %#v", c.Expected.Effects, wantEffects)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			// The state does not depend on the reply.
			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			// Exactly the effects of the vector: [speak(target)] for an empty reply.
			if !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
				t.Errorf("effects = %#v, want %#v", gotEffects, c.Expected.Effects)
			}
			// The invariant: no speak effect with empty text, in the vector and in the result.
			for _, effects := range [][]Effect{c.Expected.Effects, gotEffects} {
				for i, e := range effects {
					if e.Kind == EffectSpeak && e.Text == "" {
						t.Errorf("effect %d is a speak effect with empty text: %#v", i, effects)
					}
				}
			}

			// Reproducible: the same state and input give the same result.
			againState, againEffects := Step(start, c.Input)
			if !reflect.DeepEqual(gotState, againState) || !reflect.DeepEqual(gotEffects, againEffects) {
				t.Errorf("step is not reproducible: %+v %+v vs %+v %+v", gotState, gotEffects, againState, againEffects)
			}
			// Pure: the input state is not modified.
			if !reflect.DeepEqual(start, c.Start) {
				t.Errorf("input state was modified: %+v", start)
			}
		})
	}
}
