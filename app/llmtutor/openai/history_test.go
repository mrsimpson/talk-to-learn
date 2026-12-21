package openai_test

// WHY: the conductor feeds the exchanges it logged to the adapter, and the adapter maps them
// into wire messages between the system message and the user transcript. The decoded request
// body is the pin — the wire is the contract the OpenAI-compatible server receives.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestCompleteSendsHistoryBetweenSystemAndTranscript(t *testing.T) {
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
	req := session.LLMRequest{
		Transcript: "Wie geht es dir?",
		History: []session.Message{
			{Role: session.RoleUser, Content: "Hallo"},
			{Role: session.RoleAssistant, Content: "Hallo! Wie geht es dir?"},
		},
	}
	if _, err := client.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	if len(got.Messages) != 4 {
		t.Fatalf("messages = %+v, want exactly the system message, the two history messages and the user transcript", got.Messages)
	}
	if got.Messages[0].Role != "system" {
		t.Errorf("first message role = %q, want \"system\"", got.Messages[0].Role)
	}
	want := []wireChatMessage{
		{Role: "user", Content: "Hallo"},
		{Role: "assistant", Content: "Hallo! Wie geht es dir?"},
		{Role: "user", Content: "Wie geht es dir?"},
	}
	if !reflect.DeepEqual(got.Messages[1:], want) {
		t.Errorf("messages after the system message:\n got  %+v\n want %+v: the history travels between the system message and the transcript, in order", got.Messages[1:], want)
	}
}
