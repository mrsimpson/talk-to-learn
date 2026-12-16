package openai_test

// WHY: provenance — the D1 judge's scratch probes against da4803b. Each content below is a
// live-shape payload the current parser reads wrong: the strict decline rule over-matches
// trailing content, the lenient bounds are literal-whitespace brittle, and a truncated reply
// slips through as a success. Every test pins the correct reading so the D2 parser rewrite
// cannot regress past it.

import (
	"context"
	"net/http"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the decline rule — an object is declined when a quote-brace appears anywhere in the raw
// bytes behind it — flips verdicts on trailing content: with two valid objects the judge's probe
// read the second one's verdict, because the first object's own trailing content declined it.
// The pre-D1 reading is the pin: the first decodable object answers.
// (D1 judge, scratch runs against da4803b.)
func TestStrictReadsSurviveTrailingContent(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    session.LLMAnswer
	}{
		{
			name:    "two valid objects, the first one answers",
			content: `{"verdict": "wrong", "target": "", "reply": "Eins."} {"verdict": "correct", "target": "", "reply": "Zwei."}`,
			want:    session.LLMAnswer{Verdict: "wrong", Target: "", Reply: "Eins."},
		},
		{
			name:    "prose with a JSON example after the object",
			content: `{"verdict": "wrong", "target": "A.", "reply": "Fast."} Beispiel: {"x": "y"} ende`,
			want:    session.LLMAnswer{Verdict: "wrong", Target: "A.", Reply: "Fast."},
		},
		{
			name:    "trailing text carries an escaped quote",
			content: `{"verdict": "wrong", "target": "A.", "reply": "Fast."} \"}`,
			want:    session.LLMAnswer{Verdict: "wrong", Target: "A.", Reply: "Fast."},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := serve(t, http.StatusOK, chatResponseBody(t, tc.content, ""))
			client := openai.New(testConfig(srv.URL))

			got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err != nil {
				t.Fatalf("Complete = %v, want the parsed answer: the valid object must survive whatever follows it", err)
			}
			if got != tc.want {
				t.Errorf("Complete = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// WHY: the lenient bounds are literal-whitespace brittle: the judge's probes showed a compact
// `","reply"` boundary emptying the target while the verdict recovers, and pretty-printed
// `"\n}` or `" }` reply endings emptying the reply — a "successful" answer with an empty reply.
// The target bound is the quote-comma-quote-"reply" key sequence and the reply bound the closing
// quote-brace, both whitespace-tolerant; stray quotes inside the fields stay recovered.
// (D1 judge, scratch runs against da4803b.)
func TestLenientBoundsTolerateWhitespaceAndCompactKeys(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    session.LLMAnswer
	}{
		{
			name:    "compact target-to-reply boundary",
			content: `{"verdict":"wrong","target":"Ich brauche "Milch" bitte.","reply":"Gut."}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  `Ich brauche "Milch" bitte.`,
				Reply:   "Gut.",
			},
		},
		{
			name:    "reply closed by a newline before the brace",
			content: `{"verdict": "wrong", "target": "", "reply": "Richtig! „Milch" ist einwandfrei."` + "\n" + `}`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  "",
				Reply:   `Richtig! „Milch" ist einwandfrei.`,
			},
		},
		{
			name:    "reply closed by a space before the brace",
			content: `{"verdict": "wrong", "target": "", "reply": "Richtig! „Milch" ist einwandfrei." }`,
			want: session.LLMAnswer{
				Verdict: "wrong",
				Target:  "",
				Reply:   `Richtig! „Milch" ist einwandfrei.`,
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

// WHY: verdict and target recoverable but the reply cut off with no closing quote-brace is a
// token-limit truncation: today the lenient scan returns it as a success with an empty reply,
// and a half-recovered answer must not masquerade as one — the session falls back on a visible
// failure instead. (D1 judge, scratch runs against da4803b.)
func TestTruncatedReplyIsAnError(t *testing.T) {
	content := `{"verdict": "wrong", "target": "Ich möchte ein Brot kaufen.", "reply": "Fast ric`
	srv := serve(t, http.StatusOK, chatResponseBody(t, content, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil {
		t.Fatalf("Complete = %+v, nil: a reply cut off with no closing quote-brace must fail visibly, never masquerade as a successful answer", got)
	}
	if got != (session.LLMAnswer{}) {
		t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
	}
}
