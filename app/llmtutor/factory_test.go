package llmtutor_test

// WHY: the factory is the one place a provider name becomes an adapter, so its tests pin the
// mapping through the port alone — a fake server answers in the wire the provider speaks, and the
// test asserts which wire the factory chose.

import (
	"context"
	"encoding/json"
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

// WHY: the composition root validates the tuned prompt through this block (it may import the
// parent, not the shared child), so the wrapper must pass the verdict of the shared validator
// through untouched — a known-placeholder template is accepted, an unknown one is rejected.
func TestValidateScenarioPromptAcceptsAndRejects(t *testing.T) {
	if err := llmtutor.ValidateScenarioPrompt("A {{target_language}} tutor with {{difficulty}}."); err != nil {
		t.Errorf("ValidateScenarioPrompt(known placeholders) = %v, want nil", err)
	}
	err := llmtutor.ValidateScenarioPrompt("A {{target}} tutor.")
	if err == nil || !strings.Contains(err.Error(), "{{target}}") {
		t.Errorf("ValidateScenarioPrompt(unknown placeholder) = %v, want an error naming {{target}}", err)
	}
}

// WHY: the factory must carry the tuned template into the adapter, so the system prompt on the
// wire is the rendered template and not the built-in prompt — the whole tuning path in one pin.
func TestNewPassesTheScenarioPromptToTheAdapter(t *testing.T) {
	var system string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) > 0 {
			system = body.Messages[0].Content
		}
		io.WriteString(w, `{"choices":[{"index":0,"message":{"role":"assistant","content":`+quote(verdictJSON)+`},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	cfg := factoryConfig("openai", srv.URL)
	cfg.ScenarioPrompt = "Custom {{target_language}} tutor at {{mother_tongue_code}}."
	llm := llmtutor.New(cfg)
	if _, err := llm.Complete(context.Background(), session.LLMRequest{Transcript: "Hallo"}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if want := "Custom German tutor at en."; system != want {
		t.Errorf("system prompt = %q, want %q (the factory must pass the tuned template to the adapter)", system, want)
	}
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}
