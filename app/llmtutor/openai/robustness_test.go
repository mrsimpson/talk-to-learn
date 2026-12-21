package openai_test

// WHY: these tests harden the adapter against misbehaving networks and chatty models — the
// increment-A judge's P3 findings — so they live apart from the contract suite in
// client_test.go, which pins the happy path and the declared error paths.

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: a chatty reasoning model can leak an unterminated brace before the real JSON; the scan
// must skip past that brace and still find the verdict instead of giving up and losing it.
func TestCompleteSkipsAnUnterminatedBraceAndFindsTheAnswer(t *testing.T) {
	content := "I think {maybe about this. " + answer
	srv := serve(t, http.StatusOK, chatResponseBody(t, content, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err != nil {
		t.Fatalf("Complete = %v, want the answer behind the stray brace", err)
	}
	if !reflect.DeepEqual(got, wantAnswer) {
		t.Errorf("Complete = %+v, want %+v", got, wantAnswer)
	}
}

// WHY: the conductor publishes err.Error() verbatim into the TUI, so a proxy HTML error page
// must not flood the screen: the error body stays capped while the status survives.
func TestCompleteCapsTheErrorBodyOfANon200(t *testing.T) {
	filler := strings.Repeat("x", 100*1024)
	srv := serve(t, http.StatusBadGateway, filler)
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil {
		t.Fatalf("Complete = %+v, nil: HTTP %d must fail visibly", got, http.StatusBadGateway)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d", http.StatusBadGateway)) {
		t.Errorf("error = %q, want it to carry the status %d", err, http.StatusBadGateway)
	}
	// WHY: 2 KB is a generous bound — enough for the status line plus a useful body excerpt,
	// small enough that a 100 KB proxy page can never reach the screen.
	const maxErrorLen = 2048
	if len(err.Error()) > maxErrorLen {
		t.Errorf("error length = %d bytes, want at most %d: the 100 KB body must not be echoed into the TUI",
			len(err.Error()), maxErrorLen)
	}
	if !reflect.DeepEqual(got, session.LLMAnswer{}) {
		t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
	}
}

// WHY: a success body past the cap is a half-read JSON, and a guessed answer from a truncated
// payload is worse than a visible failure — the oversized response must error out.
func TestCompleteFailsOnAnOversizedSuccessBody(t *testing.T) {
	// WHY: the padding keeps the answer valid while pushing the body past the 1 MB cap, so a
	// passing adapter cannot pass by accidentally failing to parse.
	content := answer + strings.Repeat(" ", 1<<20)
	srv := serve(t, http.StatusOK, chatResponseBody(t, content, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil {
		t.Fatalf("Complete = %+v, nil: a body over 1 MB must fail, never yield a parsed answer", got)
	}
	if !reflect.DeepEqual(got, session.LLMAnswer{}) {
		t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
	}
}
