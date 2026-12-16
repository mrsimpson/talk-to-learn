package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The malformed-answer fallback (ADR 0006: speak the reply, no verdict, no capability update).
//
// Malformed, in the mode awaiting-llm, means:
//   - the verdict is empty or unknown (neither "wrong" nor "correct"), or
//   - the verdict is "wrong" but the target normalizes to "" (empty, whitespace-only,
//     punctuation-only). Unguarded, such an answer would enter correcting with an expected
//     sentence the repeat check cannot match meaningfully: silence or "?!" would end the loop.
//     With the guard, the correcting branch can assume normalize(Expected) != "".
//
// Decided here:
//   - End state: listening, no expected sentence. The request cycle is over; the machine must
//     not stay stuck in awaiting-llm, and the correction loop is not entered.
//   - Effects: speak(reply) only. No target, no verdict, no capability update.
//   - Empty reply: nothing to speak, so the effects are the empty list; the machine still
//     returns to listening.
//   - The target of a malformed answer is ignored.
//
// Not pinned here: the verdict "correct" (not handled yet; it falls to the default today: state
// unchanged, no effects; the next cycle decides it), evidence effects, attempt counters.

func TestMalformedAnswerFallsBackToSpeakingTheReply(t *testing.T) {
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
			// Vector sanity: an llm-answer in awaiting-llm that really is malformed. The verdict
			// "correct" is out of scope. A wrong verdict must have a target that normalizes to "",
			// so that without the guard it would enter correcting.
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
				if normalize(c.Input.Answer.Target) != "" {
					t.Fatalf("vector wrong verdict target %q normalizes to %q, want \"\"", c.Input.Answer.Target, normalize(c.Input.Answer.Target))
				}
			}
			// Vector sanity: the expected result follows the documented decision.
			if c.Expected.State != New() {
				t.Fatalf("vector expected state = %+v, want %+v", c.Expected.State, New())
			}
			wantEffects := []Effect{}
			if c.Input.Answer.Reply != "" {
				wantEffects = []Effect{{Kind: EffectSpeak, Text: c.Input.Answer.Reply}}
			}
			if !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %#v, want %#v", c.Expected.Effects, wantEffects)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			// Back to listening, never correcting, never stuck in awaiting-llm.
			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			// Only the reply is spoken (or nothing for an empty reply); never the target.
			if !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
				t.Errorf("effects = %#v, want %#v", gotEffects, c.Expected.Effects)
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
