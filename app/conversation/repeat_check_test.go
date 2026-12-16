package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The repeat check: in the mode correcting, the learner's transcript is compared with
// State.Expected by rules inside the machine. The LLM is never asked and can never end the loop
// (ADR 0006). Only a match leaves the loop.
//
// Normalization is a decided product choice. Inside the machine only language-neutral rules apply,
// to both sides of the comparison: case folding, stripping punctuation, collapsing whitespace.
// Language-specific normalization (umlaut transliteration "oe" for "ö", Unicode NFC/NFD) will come
// later from language packs as data; it is deliberately NOT pinned here.
//
// This cycle does not pin: attempt counters, evidence recording, showing the difference, the
// verdict correct, malformed answers.

// loadCorrectingCases loads a defaultsVector (named cases with start, input, expected) and checks
// that every case starts in the mode correcting with a target, or it proves nothing.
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

func TestMatchingRepetitionEndsTheLoop(t *testing.T) {
	v := loadCorrectingCases(t, "testdata/repeat_matches_expected_ends_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Input.Kind != KindTranscript {
				t.Fatalf("vector input kind = %q, want %q", c.Input.Kind, KindTranscript)
			}
			// The loop ends in listening with the target cleared, and there are no effects yet.
			if c.Expected.State != New() {
				t.Fatalf("vector expected state = %+v, want %+v", c.Expected.State, New())
			}
			if c.Expected.Effects == nil || len(c.Expected.Effects) != 0 {
				t.Fatalf("vector expected effects = %#v, want the empty list", c.Expected.Effects)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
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

func TestMismatchingRepetitionKeepsTheLoopAliveAndSpeaksTheTargetAgain(t *testing.T) {
	v := loadCorrectingCases(t, "testdata/repeat_mismatch_keeps_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Input.Kind != KindTranscript {
				t.Fatalf("vector input kind = %q, want %q", c.Input.Kind, KindTranscript)
			}
			// The target stays and the learner hears the target, not their own transcript.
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

func TestLLMAnswerCannotEndOrChangeTheLoop(t *testing.T) {
	v := loadCorrectingCases(t, "testdata/llm_cannot_end_the_loop.json")

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// The case must be a well-formed wrong verdict with a DIFFERENT target.
			if c.Input.Kind != KindLLMAnswer || c.Input.Answer.Verdict != VerdictWrong {
				t.Fatalf("vector input = %+v, want an llm-answer with verdict %q", c.Input, VerdictWrong)
			}
			if c.Input.Answer.Target == "" || c.Input.Answer.Target == c.Start.Expected {
				t.Fatalf("vector answer target = %q, want a non-empty target different from %q", c.Input.Answer.Target, c.Start.Expected)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			// The state stays byte-equal, the ORIGINAL expected sentence included.
			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if gotState.Expected != c.Start.Expected {
				t.Errorf("expected = %q, want the original %q", gotState.Expected, c.Start.Expected)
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
