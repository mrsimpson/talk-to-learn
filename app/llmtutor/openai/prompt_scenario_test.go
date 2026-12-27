package openai_test

// WHY: F1 — the learner names a situation or the situation emerges from the first utterance,
// and the tutor plays a person in it; a prompt that only judges isolated sentences cannot
// lead a conversation. The system message must fix the practice scenario and keep the quote
// escape rule the recorded live failure made necessary. The German pins stay in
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

func TestSystemMessageFixesAScenarioTheTutorConducts(t *testing.T) {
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
	// WHY: a live run gave the learner only their own lines, so nobody spoke to them.
	if !strings.Contains(sys.Content, "what YOU say to the learner, never what the learner should say") {
		t.Errorf("system message = %q, want the line to be the partner's own", sys.Content)
	}
	if !strings.Contains(sys.Content, "scenario") {
		t.Errorf("system message = %q, want it to fix a practice scenario the tutor conducts (F1)", sys.Content)
	}
	// WHY: the recorded live failure was unescaped quotes inside strings breaking the JSON —
	// the escape rule must stay in the prompt, written as the two characters backslash-quote.
	if !strings.Contains(sys.Content, `\"`) {
		t.Errorf("system message = %q, want the escape rule for double quotes inside JSON strings", sys.Content)
	}
}
