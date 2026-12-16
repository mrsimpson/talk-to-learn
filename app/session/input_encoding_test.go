package session_test

import (
	"encoding/json"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// The input of the session is plain data with a language-neutral encoding (design: no engine
// types in a port contract): kind, text, command; text and command are omitted when empty. The
// command names are the session's own vocabulary and part of that contract.
func TestInputEncodingAndCommandVocabularyAreStable(t *testing.T) {
	cases := []struct {
		name  string
		input session.Input
		want  string
	}{
		{
			"turn-end",
			session.Input{Kind: session.InputTurnEnd, Text: "Ich möchte ein Brot kaufen"},
			`{"kind":"turn-end","text":"Ich möchte ein Brot kaufen"}`,
		},
		{
			"repeat-target",
			session.Input{Kind: session.InputCommand, Command: session.CommandRepeatTarget},
			`{"kind":"command","command":"repeat-target"}`,
		},
		{
			"listen-again",
			session.Input{Kind: session.InputCommand, Command: session.CommandListenAgain},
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

// The reasons of the dropped events for commands are part of the same contract: a client may
// switch on them. The vectors spell them out; this pins that the exported constants agree.
func TestDropReasonsAreStable(t *testing.T) {
	if session.ReasonUnknownCommand != "unknown-command" {
		t.Errorf("ReasonUnknownCommand = %q, want unknown-command", session.ReasonUnknownCommand)
	}
	if session.ReasonNothingSpoken != "nothing-spoken" {
		t.Errorf("ReasonNothingSpoken = %q, want nothing-spoken", session.ReasonNothingSpoken)
	}
	if session.ReasonBargeIn != "barge-in" {
		t.Errorf("ReasonBargeIn = %q, want barge-in", session.ReasonBargeIn)
	}
}
