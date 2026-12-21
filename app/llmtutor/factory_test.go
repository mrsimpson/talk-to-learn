package llmtutor_test

// WHY: the factory is the one place a provider name becomes an adapter, so its tests pin the
// mapping through the port alone — a fake server answers in the wire the provider speaks, and the
// test asserts which wire the factory chose.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

const verdictJSON = `{"verdict":"correct","guidance":{"feedback":{"en":"Good.","de":"Gut."},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`

func factoryConfig(provider, baseURL string) llmtutor.Config {
	return llmtutor.Config{Provider: provider, BaseURL: baseURL, Model: "m", APIKey: "k", MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}
}

// WHY: provider "anthropic" must reach the native Messages adapter, not a stub and not the
// OpenAI wire — the fake answers only on /v1/messages, in the Messages envelope.
func TestNewBuildsTheNativeAnthropicAdapter(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		io.WriteString(w, `{"type":"message","role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":`+quote(verdictJSON)+`}]}`)
	}))
	defer srv.Close()

	llm := llmtutor.New(factoryConfig("anthropic", srv.URL))
	got, err := llm.Complete(context.Background(), session.LLMRequest{Transcript: "Hallo"})
	if err != nil {
		t.Fatalf("Complete = %v, want the Anthropic adapter's parsed answer", err)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", gotPath)
	}
	if got.Verdict != "correct" {
		t.Errorf("verdict = %q, want correct", got.Verdict)
	}
}

// WHY: an unknown provider must keep failing visibly at the first call — a misconfiguration is
// never a silent fallback to another engine.
func TestNewFailsVisiblyForAnUnknownProvider(t *testing.T) {
	llm := llmtutor.New(factoryConfig("nope", "http://127.0.0.1:1"))
	_, err := llm.Complete(context.Background(), session.LLMRequest{Transcript: "Hallo"})
	if err == nil || !strings.Contains(err.Error(), `unknown provider "nope"`) {
		t.Fatalf("Complete error = %v, want it to name the unknown provider", err)
	}
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}
