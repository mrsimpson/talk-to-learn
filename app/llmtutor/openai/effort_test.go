package openai_test

// WHY: the S2-lite probes (the development plan's S2-lite section) showed that reasoning volume
// dominates the turn's latency and that `reasoning_effort: "low"` is the knob that holds the
// schema and the verdicts at 2.3–4.5 s. The wire is the contract: a configured effort must
// travel in the request body verbatim, and an unset one must not invent the field.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func captureServer(t *testing.T, body *map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, chatResponseBody(t, answer, ""))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCompleteSendsTheConfiguredReasoningEffort(t *testing.T) {
	var body map[string]any
	srv := captureServer(t, &body)
	cfg := testConfig(srv.URL)
	cfg.ReasoningEffort = "low"
	client := openai.New(cfg)

	if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if got := body["reasoning_effort"]; got != "low" {
		t.Errorf("request reasoning_effort = %v, want \"low\": the configured effort must travel on the wire", got)
	}
}

func TestCompleteOmitsTheReasoningEffortWhenUnset(t *testing.T) {
	var body map[string]any
	srv := captureServer(t, &body)
	client := openai.New(testConfig(srv.URL))

	if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if v, ok := body["reasoning_effort"]; ok {
		t.Errorf("request carries reasoning_effort = %v, want the field omitted when no effort is configured", v)
	}
}
