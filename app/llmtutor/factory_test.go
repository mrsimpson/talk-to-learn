package llmtutor_test

// WHY: the factory is the one place a provider name becomes an adapter, so its tests pin the
// mapping through the port alone — a fake server answers in the wire the provider speaks, and the
// test asserts which wire the factory chose.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor"
	"github.com/mrsimpson/talk-to-learn/app/session/llm"
)

const verdictJSON = `{"verdict":"correct","guidance":{"feedback":{"en":"Good.","de":"Gut."},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`

func factoryConfig(protocol, baseURL string) llmtutor.Config {
	return llmtutor.Config{Protocol: protocol, BaseURL: baseURL, Model: "m", APIKey: "k", MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}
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

	client := llmtutor.New(factoryConfig("anthropic", srv.URL))
	got, err := client.Complete(context.Background(), llm.Request{Transcript: "Hallo"})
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

// WHY: an unknown protocol must keep failing visibly at the first call — a misconfiguration is
// never a silent fallback to another engine.
func TestNewFailsVisiblyForAnUnknownProtocol(t *testing.T) {
	client := llmtutor.New(factoryConfig("nope", "http://127.0.0.1:1"))
	_, err := client.Complete(context.Background(), llm.Request{Transcript: "Hallo"})
	if err == nil || !strings.Contains(err.Error(), `unknown wire protocol "nope"`) {
		t.Fatalf("Complete error = %v, want it to name the unknown protocol", err)
	}
}

// WHY: the composition root validates the tuned prompt through this block (it may import the
// parent, not the prompting child), so the wrapper must pass the verdict of the validator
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

	cfg := factoryConfig("openai-compatible", srv.URL)
	cfg.ScenarioPrompt = "Custom {{target_language}} tutor at {{mother_tongue_code}}."
	client := llmtutor.New(cfg)
	if _, err := client.Complete(context.Background(), llm.Request{Transcript: "Hallo"}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if want := "Custom German tutor at en."; system != want {
		t.Errorf("system prompt = %q, want %q (the factory must pass the tuned template to the adapter)", system, want)
	}
}

// WHY: a stalled server must end the request, not the turn's patience: the deadline is the
// block's, so no caller has to remember it.
func TestNewEndsAStalledRequestAtTheTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)

	cfg := factoryConfig("openai-compatible", srv.URL)
	cfg.Timeout = 50 * time.Millisecond
	_, err := llmtutor.New(cfg).Complete(context.Background(), llm.Request{Transcript: "Hallo"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Complete = %v, want the deadline", err)
	}
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}
