package openai_test

// WHY: the languages are fixed by the system prompt until the M9 language packs carry them as
// data: the PRACTICE language — the sentence the learner repeats — is the configured target
// (German here), while the guidance layer is the mother tongue (the instruction language, the
// user's decision). The pin reads the request the server really receives, not the Go constant:
// the wire is the contract.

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

func TestSystemMessageFixesThePracticeLanguageAndTheMotherTongueGuidance(t *testing.T) {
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
	// WHY: naming the tutor is not enough — the prompt must fix the language of the practice
	// sentence, or a reasoning model may drift; the practice stays in the target language until
	// the language packs (M9) carry the language as data.
	if !strings.Contains(sys.Content, "German") {
		t.Errorf("system message = %q, want it to mention German: the tutor is a German tutor until the language packs (M9)", sys.Content)
	}
	if !strings.Contains(sys.Content, "in German") {
		t.Errorf("system message = %q, want it to fix the practice language: the sentence to repeat is German until the language packs (M9)", sys.Content)
	}
	// WHY: the guidance layer is the mother tongue — the instruction language the tutor speaks —
	// so the prompt must anchor it to the configured mother tongue, not leave it to the model.
	if !strings.Contains(sys.Content, "mother-tongue instruction layer") {
		t.Errorf("system message = %q, want it to fix the guidance to the mother tongue (the instruction language)", sys.Content)
	}
}
