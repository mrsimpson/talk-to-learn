package openai_test

// WHY: the reply language is fixed by the system prompt until the M9 language packs: the
// learner-facing reply — and the correction target — are German. The pin reads the request the
// server really receives, not the Go constant: the wire is the contract.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestSystemMessageFixesTheReplyLanguageToGerman(t *testing.T) {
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
	if !strings.Contains(sys.Content, "German") {
		t.Errorf("system message = %q, want it to mention German: the tutor is a German tutor until the language packs (M9)", sys.Content)
	}
	// WHY: naming the tutor is not enough — the prompt must fix the language of the
	// learner-facing reply, or a reasoning model may answer in English; the reply and the target
	// are German until the language packs (M9) carry the language as data.
	if !strings.Contains(sys.Content, "in German") {
		t.Errorf("system message = %q, want it to fix the reply language: the learner-facing reply and the target are German until the language packs (M9)", sys.Content)
	}
}
