package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The machine-level command "repeat-target" (MVP command set): Input carries the name of the
// command in Input.Command (JSON "command"), so commands stay distinguishable once more of them
// exist. In the mode correcting, repeat-target re-speaks the target verbatim and changes nothing
// else. Every other combination (unknown or empty command, other modes) is a no-op.
//
// API the tests expect: Input.Command (string-based, JSON tag "command,omitempty") and the named
// constant CommandRepeatTarget with the value "repeat-target".
//
// Not pinned here: listen-again (session-level), what the conductor does with a no-op command,
// attempt counters.

func TestRepeatTargetCommand(t *testing.T) {
	raw, err := os.ReadFile("testdata/repeat_target_command.json")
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

	// Vector sanity: every case is a command input, the constant's value is the one the vector
	// uses, and the vector covers the positive behavior and the whole no-op boundary.
	if string(CommandRepeatTarget) != "repeat-target" {
		t.Fatalf("CommandRepeatTarget = %q, want %q", CommandRepeatTarget, "repeat-target")
	}
	var speaking, unknown, empty, inListening, inAwaiting int
	for _, c := range v.Cases {
		if c.Input.Kind != KindCommand {
			t.Fatalf("case %q input kind = %q, want %q", c.Name, c.Input.Kind, KindCommand)
		}
		switch {
		case c.Start.Mode == ModeCorrecting && c.Input.Command == CommandRepeatTarget:
			speaking++
			if c.Start.Expected == "" || c.Start.Expected == normalize(c.Start.Expected) {
				t.Fatalf("case %q expected = %q, want a non-empty target that normalization would change", c.Name, c.Start.Expected)
			}
		case c.Start.Mode == ModeCorrecting && string(c.Input.Command) == "":
			empty++
		case c.Start.Mode == ModeCorrecting:
			unknown++
		case c.Start.Mode == ModeListening && c.Input.Command == CommandRepeatTarget:
			inListening++
		case c.Start.Mode == ModeAwaitingLLM && c.Input.Command == CommandRepeatTarget:
			inAwaiting++
		}
	}
	if speaking == 0 || unknown == 0 || empty == 0 || inListening == 0 || inAwaiting == 0 {
		t.Fatalf("vector coverage: speaking=%d unknown=%d empty=%d listening=%d awaiting=%d, want every group non-empty",
			speaking, unknown, empty, inListening, inAwaiting)
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// The vector expresses the rule: the state is always the start state; only
			// repeat-target in correcting speaks, and it speaks the raw Expected text.
			wantEffects := []Effect{}
			if c.Start.Mode == ModeCorrecting && c.Input.Command == CommandRepeatTarget {
				wantEffects = []Effect{{Kind: EffectSpeak, Text: c.Start.Expected}}
			}
			if !reflect.DeepEqual(c.Expected.State, c.Start) {
				t.Fatalf("vector expected state = %+v, want the start state %+v", c.Expected.State, c.Start)
			}
			if c.Expected.Effects == nil || !reflect.DeepEqual(c.Expected.Effects, wantEffects) {
				t.Fatalf("vector expected effects = %#v, want %#v", c.Expected.Effects, wantEffects)
			}
			start := c.Start

			gotState, gotEffects := Step(start, c.Input)

			if !reflect.DeepEqual(gotState, c.Expected.State) {
				t.Errorf("state = %+v, want %+v", gotState, c.Expected.State)
			}
			if gotEffects == nil || !reflect.DeepEqual(gotEffects, c.Expected.Effects) {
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
