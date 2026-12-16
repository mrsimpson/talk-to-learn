package openai_test

// WHY: a live run against the real model returned a German reply whose quote pairs mix the
// German opening quote „ with UNESCAPED ASCII closing quotes, so the payload is not valid JSON
// and the strict-first parse lost the answer entirely. The schema is fixed and small
// (verdict/target/reply), so the adapter may recover the three fields leniently — but it must
// never guess a verdict: whatever it cannot recover stays a visible failure.

import (
	"context"
	"net/http"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: this is the exact content a live run returned — provenance: the real model, a sentence as
// simple as "Ich brauche Milch"; the reply opens with the German quote „ and closes it with an
// unescaped ASCII quote twice. The failure is nondeterministic: another run escaped its quotes
// fine, so the fix belongs in the parser, not in a retry.
const recordedLiveFailure = `{"verdict": "correct", "target": "", "reply": "Richtig! „Ich brauche Milch" ist grammatisch einwandfrei – bei nicht zählbaren Nomen wie „Milch" lässt man den Artikel einfach weg. Gut so!"}`

func TestCompleteParsesTheRecordedLiveFailure(t *testing.T) {
	srv := serve(t, http.StatusOK, chatResponseBody(t, recordedLiveFailure, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed answer: unescaped quotes inside the reply must not lose the verdict", err)
	}
	want := session.LLMAnswer{
		Verdict: "correct",
		Target:  "",
		Reply:   `Richtig! „Ich brauche Milch" ist grammatisch einwandfrei – bei nicht zählbaren Nomen wie „Milch" lässt man den Artikel einfach weg. Gut so!`,
	}
	if got != want {
		t.Errorf("Complete = %+v, want %+v", got, want)
	}
}

// WHY: the schema is fixed at three keys, so every malformed-but-recoverable variant has exactly
// one reading; each row pins that reading field by field. The lenient reply scan must take the
// LAST `"}` of the object — the first would cut the reply short — and the target is bounded by
// the `", "reply"` key boundary, not by its own stray quotes.
func TestCompleteParsesUnescapedQuotesEverywhere(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    session.LLMAnswer
	}{
		{
			name:    "unescaped quotes mid-reply",
			content: `{"verdict": "wrong", "target": "Ich habe ein Brot.", "reply": "Fast! Du meinst „Brot" und "ein" — der Rest passt."}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  "Ich habe ein Brot.",
				Reply:   `Fast! Du meinst „Brot" und "ein" — der Rest passt.`,
			},
		},
		{
			name:    "unescaped quotes in the target",
			content: `{"verdict": "wrong", "target": "Ich brauche "Milch" bitte.", "reply": "Bitte sag: Ich brauche Milch."}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  `Ich brauche "Milch" bitte.`,
				Reply:   "Bitte sag: Ich brauche Milch.",
			},
		},
		{
			name:    "odd whitespace around colons",
			content: `{"verdict" : "wrong", "target" : "", "reply" : "Fast richtig."}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  "",
				Reply:   "Fast richtig.",
			},
		},
		{
			name:    "escaped quotes inside the reply stay valid JSON",
			content: `{"verdict": "wrong", "target": "", "reply": "Du sagst \"Brot\" bitte."}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  "",
				Reply:   `Du sagst "Brot" bitte.`,
			},
		},
		{
			name:    "the reply contains the substring quote-brace",
			content: `{"verdict": "wrong", "target": "", "reply": "Er tippte "} und stopp."}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  "",
				Reply:   `Er tippte "} und stopp.`,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := serve(t, http.StatusOK, chatResponseBody(t, tc.content, ""))
			client := openai.New(testConfig(srv.URL))

			got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err != nil {
				t.Fatalf("Complete = %v, want the parsed answer: the schema is fixed, this content is recoverable", err)
			}
			if got != tc.want {
				t.Errorf("Complete = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// WHY: leniency recovers fields of a recognizable answer; it must never invent one. Content
// without the verdict pattern stays a visible failure and the session's malformed fallback owns
// it from there.
func TestCompleteStillRefusesWhatItCannotRecover(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"no verdict key", `{"answer": "maybe"}`},
		{"prose without JSON", "I think the learner was almost right, but I am not sure."},
		{"empty content", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := serve(t, http.StatusOK, chatResponseBody(t, tc.content, ""))
			client := openai.New(testConfig(srv.URL))

			got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err == nil {
				t.Fatalf("Complete = %+v, nil: %s must fail visibly, lenient parsing must never guess a verdict", got, tc.name)
			}
			if got != (session.LLMAnswer{}) {
				t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
			}
		})
	}
}

// WHY: the strict parse stays first — a payload that is already valid JSON, whatever its key
// order or nesting inside strings, must decode through encoding/json untouched, so leniency can
// never rewrite a well-formed answer.
func TestCompletePrefersTheStrictParseOfWellFormedJSON(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    session.LLMAnswer
	}{
		{
			name:    "shuffled key order",
			content: `{"reply": "Fast richtig.", "verdict": "wrong", "target": "Ich möchte ein Brot kaufen."}`,
			want:    wantAnswer,
		},
		{
			name:    "nested object inside the reply",
			content: `{"verdict": "wrong", "target": "", "reply": "Denk an {\"artikel\": \"das Brot\"}."}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  "",
				Reply:   `Denk an {"artikel": "das Brot"}.`,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := serve(t, http.StatusOK, chatResponseBody(t, tc.content, ""))
			client := openai.New(testConfig(srv.URL))

			got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err != nil {
				t.Fatalf("Complete = %v, want the parsed answer: valid JSON must decode, strictly", err)
			}
			if got != tc.want {
				t.Errorf("Complete = %+v, want %+v", got, tc.want)
			}
		})
	}
}
