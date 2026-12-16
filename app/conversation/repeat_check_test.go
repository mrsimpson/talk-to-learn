package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// WHY: the repeat check is a rule inside the machine — the LLM can never end the loop. Only
// language-neutral normalization is pinned here; language-specific rules (umlaut transliteration,
// Unicode NFC/NFD) come later from language packs as data.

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
			wantState := State{Mode: ModeAwaitingLLM}
			if !reflect.DeepEqual(c.Expected.State, wantState) {
				t.Fatalf("vector expected state = %+v, want %+v: the loop is over and the target cleared, the conversation continues", c.Expected.State, wantState)
			}
			wantEffects := []Effect{{Kind: EffectRequestLLM, Transcript: c.Input.Text}}
			if !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %+v, want %+v: the repeat flows back as a fresh turn with its verbatim transcript", c.Expected.Effects, wantEffects)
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

func TestMismatchingRepetitionKeepsTheLoopAliveAndSpeaksTheTargetAgain(t *testing.T) {
	// WHY: the mismatch cases are deliberate near-misses — a wrong, missing or extra word, a
	// word that merely starts like the right one (Brötchen vs Brot), a truncated prefix, a
	// whitespace-only transcript: a lenient matcher would end the loop on them wrongly.
	v := loadCorrectingCases(t, "testdata/repeat_mismatch_keeps_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Input.Kind != KindTranscript {
				t.Fatalf("vector input kind = %q, want %q", c.Input.Kind, KindTranscript)
			}
			if !reflect.DeepEqual(c.Expected.State, c.Start) {
				t.Fatalf("vector expected state = %+v, want the start state %+v", c.Expected.State, c.Start)
			}
			wantEffects := []Effect{{Kind: EffectSpeak, Text: c.Start.Expected}}
			if !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %+v, want %+v", c.Expected.Effects, wantEffects)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
				t.Errorf("effects = %+v, want %+v", gotEffects, c.Expected.Effects)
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
