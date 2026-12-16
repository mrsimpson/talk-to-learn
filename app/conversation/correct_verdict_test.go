package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The verdict correct (ADR 0006). There is no "replying" mode: speaking is an effect the session
// executes, so the machine returns to listening at once.
//
// Decided here:
//   - A well-formed correct answer (non-empty reply) in awaiting-llm ends the request cycle: the
//     state is New() (listening, no expected sentence) and the effects are exactly
//     [speak(reply)]. The target is irrelevant for this verdict: it is never spoken and never
//     kept, even when it is not empty.
//   - A correct answer with an empty reply leaves nothing to speak, by analogy to the malformed
//     fallback: listening, and the empty list of effects. The request cycle still ends.
//   - In the mode correcting the LLM cannot end or change the loop with any verdict, so a correct
//     answer there changes nothing.
//
// Not pinned here: evidence-recording effects, intent or redirect handling, adaptation-loop
// regeneration, attempt counters, the verdict correct in other modes.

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

	var withTarget, withEmptyReply bool
	for _, c := range v.Cases {
		if c.Input.Answer.Target != "" {
			withTarget = true
		}
		if c.Input.Answer.Reply == "" {
			withEmptyReply = true
		}
	}
	if !withTarget {
		t.Fatal("vector has no correct case with a non-empty target; the target must be proven irrelevant")
	}
	if !withEmptyReply {
		t.Fatal("vector has no correct case with an empty reply")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// Vector sanity: a well-formed correct llm-answer in awaiting-llm.
			if c.Start != (State{Mode: ModeAwaitingLLM}) {
				t.Fatalf("vector start = %+v, want mode %q", c.Start, ModeAwaitingLLM)
			}
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictCorrect {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictCorrect)
			}
			// Vector sanity: the expected result is NOT the stuck default (awaiting-llm, no
			// effects); it is listening, equal to a fresh conversation.
			if c.Expected.State == c.Start {
				t.Fatalf("vector expected state = %+v is the stuck default, want %+v", c.Expected.State, New())
			}
			if c.Expected.State != New() {
				t.Fatalf("vector expected state = %+v, want %+v", c.Expected.State, New())
			}
			// Vector sanity: only the reply is spoken, never the target; nothing for an empty reply.
			wantEffects := []Effect{}
			if c.Input.Answer.Reply != "" {
				wantEffects = []Effect{{Kind: EffectSpeak, Text: c.Input.Answer.Reply}}
			}
			if !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %#v, want %#v", c.Expected.Effects, wantEffects)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			// Back to listening, no expected sentence, never stuck in awaiting-llm.
			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			// Exactly speak(reply), or the empty list (not nil) for an empty reply.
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

func TestCorrectVerdictCannotEndOrChangeTheLoop(t *testing.T) {
	v := loadDefaultsVector(t, "testdata/correct_verdict_cannot_end_the_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// Vector sanity: a well-formed correct answer (reply and target) while correcting.
			if c.Start.Mode != ModeCorrecting || c.Start.Expected == "" {
				t.Fatalf("vector start = %+v, want mode %q with a non-empty expected sentence", c.Start, ModeCorrecting)
			}
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictCorrect {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictCorrect)
			}
			if c.Input.Answer.Reply == "" || c.Input.Answer.Target == "" {
				t.Fatalf("vector answer = %+v, want a non-empty reply and target", c.Input.Answer)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			// The state stays byte-equal, the ORIGINAL expected sentence included.
			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if gotState != c.Start {
				t.Errorf("state = %+v, want the start state %+v", gotState, c.Start)
			}
			// No effects: the empty list.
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
