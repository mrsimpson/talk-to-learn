package openai_test

// WHY: D2 judge P3 #4 — a live probe showed the machine speaking the reply and then the
// target when the verdict is wrong, and a reply that ends with a new question (a live
// example: "Möchten Sie das Brot warm oder kalt?") competes with the target the learner
// must repeat. The general rule that every reply advances the conversation must yield on a
// wrong verdict: the reply only explains the error. This file pins only the new contract;
// the scenario and language pins stay in prompt_scenario_test.go and
// prompt_language_test.go and are not repeated here.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestSystemMessageForbidsNewQuestionsOnAWrongVerdict(t *testing.T) {
	var got wireChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, chatResponseBody(t, answer, ""))
	}))
	defer srv.Close()

	client := openai.New(testConfig(srv.URL))
	if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	if len(got.Messages) != 2 {
		t.Fatalf("messages = %+v, want exactly a system and a user message", got.Messages)
	}
	sys := got.Messages[0]
	if sys.Role != "system" {
		t.Fatalf("first message role = %q, want \"system\"", sys.Role)
	}
	// WHY: this exact substring is the stable contract between RED and GREEN — the live
	// probe proved a question in the reply competes with the target on a wrong verdict, so
	// the prompt must forbid it there explicitly.
	if !strings.Contains(sys.Content, "do not ask a new question") {
		t.Errorf("system message = %q, want it to forbid a new question in the reply when the verdict is wrong (D2 P3 #4)", sys.Content)
	}
}
