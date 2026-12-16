package openai_test

// WHY: provenance — the D2 design drops the decline rule's early return on "verdict" in the
// trailing text: the D1 judge proved no pin needs it, and it costs a truncated reply — trailing
// text carrying the word "verdict" keeps the first, cut-off object instead of letting the
// lenient scan recover the full reply. Probe B; probe A (trailing carrying a literal "{") stays
// a documented residual risk and is deliberately not pinned.

import (
	"context"
	"net/http"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestATrailingVerdictWordDoesNotTruncateTheReply(t *testing.T) {
	content := `{"verdict": "wrong", "target": "", "reply": "Er tippte "} und "verdict" Ende."}`
	srv := serve(t, http.StatusOK, chatResponseBody(t, content, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed answer: the schema is fixed, this content is recoverable", err)
	}
	want := session.LLMAnswer{
		Verdict: "wrong",
		Target:  "",
		Reply:   `Er tippte "} und "verdict" Ende.`,
	}
	if got != want {
		t.Errorf("Complete = %+v, want %+v: the full reply must survive the verdict word in the trailing text", got, want)
	}
}
