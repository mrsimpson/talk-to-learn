package openai_test

// WHY: provenance — the strict scan must survive the shapes a chatty or truncated payload takes:
// the first decodable answer wins when a second object trails it, prose around the object is
// tolerated, and a truncated object is a visible failure rather than a half-recovered answer. The
// grammar-enforced response_format makes these rare (the server guarantees schema-valid JSON), but
// the scan must not regress past them. The lenient recovery path that once repaired malformed
// JSON is gone by decision — structured output replaces it — so these pin the strict path only.

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: a minimal valid nested answer for the scan tests — the verdict present and the guidance and
// translation layers populated just enough to decode into the role-based answer.
const scanAnswer = `{"verdict":"wrong","guidance":{"feedback":{"en":"Fast.","de":"Schnell."},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"Almost.","de":"Fast."},"parts":[]}}`

var scanAnswerValue = session.LLMAnswer{
	Verdict: "wrong",
	Guidance: session.Guidance{
		Feedback: session.BilingualText{MotherTongue: "Fast.", Target: "Schnell."},
	},
	Translation: session.Translation{
		Full:  session.BilingualText{MotherTongue: "Almost.", Target: "Fast."},
		Parts: []session.BilingualText{},
	},
}

// WHY: the decline rule — the first decodable object answers, and trailing content (a second
// object, prose with a JSON example) must not flip it. (D1 judge, scratch runs against da4803b.)
func TestStrictReadsSurviveTrailingContent(t *testing.T) {
	secondObject := `{"verdict":"correct","guidance":{"feedback":{"en":"","de":""},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`
	tests := []struct {
		name    string
		content string
		want    session.LLMAnswer
	}{
		{
			name:    "two valid objects, the first one answers",
			content: scanAnswer + " " + secondObject,
			want:    scanAnswerValue,
		},
		{
			name:    "prose with a JSON example after the object",
			content: scanAnswer + ` Beispiel: {"x": "y"} ende`,
			want:    scanAnswerValue,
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
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Complete = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// WHY: an object cut off with no closing brace is a truncation, not an answer: the scan finds no
// balanced object, so the failure is visible and the session falls back, rather than the adapter
// half-recovering a verdict from a fragment. (D1 judge, scratch runs against da4803b.)
func TestTruncatedAnswerIsAnError(t *testing.T) {
	content := `{"verdict": "wrong", "guidance": {"feedback": {"en": "Fast.`
	srv := serve(t, http.StatusOK, chatResponseBody(t, content, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil {
		t.Fatalf("Complete = %+v, nil: a truncated object must fail visibly, never masquerade as a successful answer", got)
	}
	if !reflect.DeepEqual(got, session.LLMAnswer{}) {
		t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
	}
}
