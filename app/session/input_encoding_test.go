package session_test

import (
	"encoding/json"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
)

// WHY: the input is plain data with a language-neutral encoding (no engine types in a port
// contract); the command names are the session's own vocabulary and part of it.
func TestInputEncodingAndCommandVocabularyAreStable(t *testing.T) {
	cases := []struct {
		name  string
		input input.Input
		want  string
	}{
		{
			"turn-end",
			input.Input{Kind: input.KindTurnEnd, Text: "Ich möchte ein Brot kaufen"},
			`{"kind":"turn-end","text":"Ich möchte ein Brot kaufen"}`,
		},
		{
			"repeat-target",
			input.Input{Kind: input.KindCommand, Command: input.CommandRepeatTarget},
			`{"kind":"command","command":"repeat-target"}`,
		},
		{
			"listen-again",
			input.Input{Kind: input.KindCommand, Command: input.CommandListenAgain},
			`{"kind":"command","command":"listen-again"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.input)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(raw) != tc.want {
				t.Errorf("wire = %s, want %s", raw, tc.want)
			}
		})
	}
}

// WHY: the drop reasons are part of the same wire contract — a client may switch on them; this
// pins the exported constants against the vectors.
func TestDropReasonsAreStable(t *testing.T) {
	if events.ReasonUnknownCommand != "unknown-command" {
		t.Errorf("ReasonUnknownCommand = %q, want unknown-command", events.ReasonUnknownCommand)
	}
	if events.ReasonNothingSpoken != "nothing-spoken" {
		t.Errorf("ReasonNothingSpoken = %q, want nothing-spoken", events.ReasonNothingSpoken)
	}
}
