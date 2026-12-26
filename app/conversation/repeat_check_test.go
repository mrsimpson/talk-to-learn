package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// WHY: the repeat check has two paths — an exact normalized match still exits by rule inside the
// machine (the fast path), while a near miss now goes to the LLM judge through the 'judging' mode,
// so the machine's old "the LLM never judges the repetition" invariant is retired. The ä/e fold (a
// user decision, live run 4) is the one language-specific tolerance pinned here; the full
// language-specific rule set (other umlaut pairs, Unicode NFC/NFD) still comes later from language
// packs as data.

func loadCorrectingCases(t *testing.T, file string) defaultsVector {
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
	for _, c := range v.Cases {
		if c.Start.Mode != ModeCorrecting || c.Start.Expected == "" {
			t.Fatalf("case %q start = %+v, want mode %q with a non-empty expected sentence", c.Name, c.Start, ModeCorrecting)
		}
	}
	return v
}

// WHY: a matching repetition still ends the correcting loop deterministically — the exit stays a
// rule inside the machine, the LLM never decides it — but it must not end the conversation in
// silence (the user's live run 2: after a correct repeat the tutor went quiet and the learner
// waited). The repeat flows back as a fresh turn: awaiting-llm plus a request-llm effect carrying
// the repeat verbatim, so the conductor logs it, requests the tutor's reaction and speaks it.
// Accepted risk: at temperature 0 the LLM could judge the verified repeat wrong and correcting
// re-enters with a new target — a wrong verdict like any other, never an LLM-decided exit.
func TestMatchingRepetitionEndsTheLoop(t *testing.T) {
	v := loadCorrectingCases(t, "testdata/repeat_matches_expected_ends_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Input.Kind != KindTranscript {
				t.Fatalf("vector input kind = %q, want %q", c.Input.Kind, KindTranscript)
			}
			wantState := State{Mode: ModeAwaitingLLM, Unscorable: true}
			if !reflect.DeepEqual(c.Expected.State, wantState) {
				t.Fatalf("vector expected state = %+v, want %+v: the loop is over and the target cleared, the conversation continues", c.Expected.State, wantState)
			}
			wantEffects := []Effect{{Kind: EffectRequestLLM, Transcript: c.Input.Text}, {Kind: EffectRecordEvidence, Text: c.Start.Expected}}
			if !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %+v, want %+v: the repeat flows back as a fresh turn with its verbatim transcript and demonstrates the target for the evidence effect", c.Expected.Effects, wantEffects)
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

// WHY: a near miss is no longer re-spoken by a deterministic rule — it goes to the LLM judge. The
// machine enters 'judging', carries the target unchanged (a wrong verdict re-speaks the same target)
// and emits one judge effect with the repeat verbatim. The deliberate near-misses (a wrong, missing
// or extra word, Brötchen vs Brot, a truncated prefix, an unrelated sentence) all reach the judge
// now; only silence (an empty transcript) is re-spoken by rule, for there is nothing to judge.
func TestMismatchingRepetitionGoesToJudging(t *testing.T) {
	v := loadCorrectingCases(t, "testdata/repeat_nearmiss_goes_to_judging.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Input.Kind != KindTranscript {
				t.Fatalf("vector input kind = %q, want %q", c.Input.Kind, KindTranscript)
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

// WHY: the judge's verdict decides the repeat's fate. Correct ends the request cycle like any correct
// verdict — the reaction IS the continuation, so a near miss costs one call, not two. Wrong re-speaks
// the SAME target (the answer's own target and reply are ignored: the learner repeats the sentence
// they were asked to repeat). Malformed falls back per ADR 0006, never re-entering correcting on garbage.
func TestJudgingVerdict(t *testing.T) {
	raw, err := os.ReadFile("testdata/judging_verdict.json")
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
			if c.Start.Mode != ModeJudging || c.Start.Expected == "" {
				t.Fatalf("case %q start = %+v, want mode %q with a non-empty expected sentence", c.Name, c.Start, ModeJudging)
			}
			if c.Input.Kind != KindLLMAnswer {
				t.Fatalf("vector input kind = %q, want %q", c.Input.Kind, KindLLMAnswer)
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

func TestLLMAnswerCannotEndOrChangeTheLoop(t *testing.T) {
	v := loadCorrectingCases(t, "testdata/llm_cannot_end_the_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// WHY: the case must be a well-formed wrong verdict with a DIFFERENT target, or the
			// test would pass vacuously.
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictWrong {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictWrong)
			}
			if c.Input.Answer.Target == "" || c.Input.Answer.Target == c.Start.Expected {
				t.Fatalf("vector answer target = %q, want a non-empty target different from %q", c.Input.Answer.Target, c.Start.Expected)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if gotState.Expected != c.Start.Expected {
				t.Errorf("expected = %q, want the original %q", gotState.Expected, c.Start.Expected)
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
