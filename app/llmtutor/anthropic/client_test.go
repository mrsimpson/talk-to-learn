package anthropic_test

// WHY: an external test package on purpose — the tests use only the public API of the block
// (anthropic.New, anthropic.Config, Complete) and the session.LLM contract. The Messages wire
// format is spoken as JSON here, not through the adapter's Go types, so the tests pin the HTTP
// contract (Anthropic's documented Messages API) without tying themselves to one implementation.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/anthropic"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the whole point of this block — *Client must satisfy the session's LLM port, so the tree
// fails to build the moment the adapter drifts from the contract.
var _ session.LLM = (*anthropic.Client)(nil)

const transcript = "Ich möchte ein Brot kaufen"

// WHY: the verdict JSON the grammar-constrained reply carries — the same nested bilingual shape
// every adapter resolves, keyed by the configured ISO codes (en/de).
const answer = `{"verdict":"wrong","guidance":{"feedback":{"en":"Almost right.","de":"Fast richtig."},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"I would like to buy a bread.","de":"Ich möchte ein Brot kaufen."},"parts":[{"en":"bread","de":"das Brot"}]}}`

var wantAnswer = session.LLMAnswer{
	Verdict: "wrong",
	Guidance: session.Guidance{
		Feedback: session.BilingualText{MotherTongue: "Almost right.", Target: "Fast richtig."},
		Scenario: session.BilingualText{},
	},
	Translation: session.Translation{
		Full:  session.BilingualText{MotherTongue: "I would like to buy a bread.", Target: "Ich möchte ein Brot kaufen."},
		Parts: []session.BilingualText{{MotherTongue: "bread", Target: "das Brot"}},
	},
}

// WHY: the test-side mirror of the request vocabulary it asserts — minimal on purpose, and it
// decodes the captured request so the assertions run against JSON the server really received.
type wireMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type wireSchema struct {
	Type       string                 `json:"type"`
	Enum       []string               `json:"enum"`
	Properties map[string]*wireSchema `json:"properties"`
	Required   []string               `json:"required"`
	Additional *bool                  `json:"additionalProperties"`
	Items      *wireSchema            `json:"items"`
}

type wireRequest struct {
	Model     string        `json:"model"`
	MaxTokens int           `json:"max_tokens"`
	System    string        `json:"system"`
	Messages  []wireMessage `json:"messages"`
	Output    *struct {
		Effort string `json:"effort"`
		Format *struct {
			Type   string      `json:"type"`
			Schema *wireSchema `json:"schema"`
		} `json:"format"`
	} `json:"output_config"`
}

// WHY: one captured exchange — the decoded body, the raw body (to assert on absent fields) and
// the headers, so a single fake server serves every request-shape assertion.
type capture struct {
	method, path string
	header       http.Header
	req          wireRequest
	raw          map[string]json.RawMessage
}

func fakeAnthropic(t *testing.T, got *capture, status int, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.header = r.Method, r.URL.Path, r.Header.Clone()
		payload, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(payload, &got.req); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if err := json.Unmarshal(payload, &got.raw); err != nil {
			t.Errorf("decode request body as an object: %v", err)
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
}

func testConfig(baseURL string) anthropic.Config {
	return anthropic.Config{BaseURL: baseURL, Model: "test-model", APIKey: "test-key", MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}
}

// WHY: the Messages response envelope — content is an array of typed blocks and stop_reason says
// why generation ended. Built from a map so a test can state exactly the blocks it needs.
func messagesBody(t *testing.T, stopReason string, blocks ...map[string]any) string {
	t.Helper()
	if blocks == nil {
		blocks = []map[string]any{}
	}
	raw, err := json.Marshal(map[string]any{
		"id": "msg_test", "type": "message", "role": "assistant", "model": "test-model",
		"content": blocks, "stop_reason": stopReason,
	})
	if err != nil {
		t.Fatalf("build fake response: %v", err)
	}
	return string(raw)
}

func textBlock(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

func okBody(t *testing.T, text string) string { return messagesBody(t, "end_turn", textBlock(text)) }

// WHY: the documented Messages contract in one place — POST {base}/v1/messages, the key as a
// Bearer token (the documented scheme; x-api-key is the legacy one and only one may be sent), the
// pinned anthropic-version, a required max_tokens, and the system prompt in the top-level
// "system" field, never as a message. Sampling parameters are not sent: version 2026-10-21 rejects
// temperature, top_p and top_k with a 400 on every model.
func TestCompleteSendsAMessagesRequest(t *testing.T) {
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, answer))
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL))
	if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	if got.method != http.MethodPost {
		t.Errorf("method = %s, want POST", got.method)
	}
	if got.path != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", got.path)
	}
	if v := got.header.Get("Authorization"); v != "Bearer test-key" {
		t.Errorf("Authorization = %q, want %q", v, "Bearer test-key")
	}
	if v := got.header.Get("x-api-key"); v != "" {
		t.Errorf("x-api-key = %q, want none: the docs say to send only one credential header", v)
	}
	if v := got.header.Get("anthropic-version"); v != "2026-10-21" {
		t.Errorf("anthropic-version = %q, want 2026-10-21", v)
	}
	if v := got.header.Get("Content-Type"); v != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", v)
	}
	if got.req.Model != "test-model" {
		t.Errorf("model = %q, want the configured %q", got.req.Model, "test-model")
	}
	if got.req.MaxTokens != 4096 {
		t.Errorf("max_tokens = %d, want 4096: the field is required by the API", got.req.MaxTokens)
	}
	if !strings.Contains(got.req.System, "verdict") {
		t.Errorf("system = %q, want the scenario prompt carrying the verdict instruction", got.req.System)
	}
	want := []wireMessage{{Role: "user", Content: transcript}}
	if !reflect.DeepEqual(got.req.Messages, want) {
		t.Errorf("messages = %+v, want only the user turn %+v: the system prompt belongs in the system field", got.req.Messages, want)
	}
	for _, field := range []string{"temperature", "top_p", "top_k"} {
		if _, ok := got.raw[field]; ok {
			t.Errorf("request carries %q: API version 2026-10-21 rejects sampling parameters", field)
		}
	}
}

// WHY: the conversation so far maps onto Messages one to one — History keeps its user/assistant
// roles in order and the current transcript is the last user message.
func TestCompleteMapsHistoryOntoMessages(t *testing.T) {
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, answer))
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL))
	_, err := client.Complete(context.Background(), session.LLMRequest{
		Transcript: transcript,
		History: []session.Message{
			{Role: session.RoleUser, Content: "Ich möchte Kaffee"},
			{Role: session.RoleAssistant, Content: "Fast richtig."},
		},
	})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	want := []wireMessage{
		{Role: "user", Content: "Ich möchte Kaffee"},
		{Role: "assistant", Content: "Fast richtig."},
		{Role: "user", Content: transcript},
	}
	if !reflect.DeepEqual(got.req.Messages, want) {
		t.Errorf("messages = %+v, want %+v", got.req.Messages, want)
	}
}

// WHY: the correction loop's near-miss path (LLMRequest.Target set) switches to the lenient
// repeat-judgment prompt and sends no history — the judge compares the repeat to the target. The
// prompt rides the system field, the target and the repeat the single user message.
func TestCompleteJudgeRequestUsesTheRepeatJudgmentPrompt(t *testing.T) {
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, `{"verdict":"correct","guidance":{"feedback":{"en":"Very good!","de":"Sehr gut!"},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`))
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL))
	gotAnswer, err := client.Complete(context.Background(), session.LLMRequest{
		Transcript: "Ich gehe nach Hause bitte",
		Target:     "Ich gehe nach Hause.",
		History:    []session.Message{{Role: session.RoleUser, Content: "ignored history"}},
	})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed judge answer", err)
	}
	if gotAnswer.Verdict != "correct" || gotAnswer.Guidance.Feedback.MotherTongue != "Very good!" {
		t.Errorf("answer = %+v, want the judge's correct verdict and reaction", gotAnswer)
	}
	if !strings.Contains(got.req.System, "correction loop") {
		t.Errorf("system = %q, want the lenient repeat-judgment prompt", got.req.System)
	}
	if len(got.req.Messages) != 1 || got.req.Messages[0].Role != "user" {
		t.Fatalf("messages = %+v, want exactly one user message: the judge gets no history", got.req.Messages)
	}
	user := got.req.Messages[0].Content
	if !strings.Contains(user, "Ich gehe nach Hause.") || !strings.Contains(user, "Ich gehe nach Hause bitte") {
		t.Errorf("user message = %q, want it to carry both the target and the repeat", user)
	}
}

// WHY: Anthropic's structured outputs (output_config.format, type json_schema) compile the schema
// into a grammar, so the reply cannot drift into prose — the same guarantee the OpenAI adapter
// gets from response_format. The request must carry the shared verdict schema on every call, with
// the bilingual keys taken from the configured pair. The deprecated top-level output_format field
// needs a beta header and must not be used.
func TestCompleteRequestsStructuredVerdictOutput(t *testing.T) {
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, answer))
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL))
	if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	if _, ok := got.raw["output_format"]; ok {
		t.Error("request carries the deprecated output_format field: use output_config.format")
	}
	if _, ok := got.raw["tools"]; ok {
		t.Error("request carries tools: the schema is enforced through output_config.format, not tool forcing")
	}
	if got.req.Output == nil || got.req.Output.Format == nil {
		t.Fatal("output_config.format was not sent: the API must enforce the answer schema")
	}
	if got.req.Output.Format.Type != "json_schema" {
		t.Errorf("output_config.format.type = %q, want json_schema", got.req.Output.Format.Type)
	}
	sc := got.req.Output.Format.Schema
	if sc == nil || sc.Type != "object" {
		t.Fatalf("schema = %+v, want an object schema", sc)
	}
	if enum := sc.Properties["verdict"].Enum; len(enum) != 2 || enum[0] != "correct" || enum[1] != "wrong" {
		t.Errorf("verdict enum = %v, want [correct wrong]", enum)
	}
	for _, key := range []string{"verdict", "guidance", "translation"} {
		if !contains(sc.Required, key) {
			t.Errorf("required = %v, want it to contain %q", sc.Required, key)
		}
	}
	if !isFalse(sc.Additional) {
		t.Error("top-level additionalProperties must be false: the API requires it on every object")
	}
	guidance := sc.Properties["guidance"]
	if guidance == nil {
		t.Fatal("schema has no guidance object")
	}
	requireBilingual(t, guidance.Properties["feedback"], "guidance.feedback")
	requireBilingual(t, guidance.Properties["scenario"], "guidance.scenario")
	translation := sc.Properties["translation"]
	if translation == nil {
		t.Fatal("schema has no translation object")
	}
	requireBilingual(t, translation.Properties["full"], "translation.full")
	parts := translation.Properties["parts"]
	if parts == nil || parts.Type != "array" || parts.Items == nil {
		t.Fatalf("translation.parts = %+v, want an array with items", parts)
	}
	requireBilingual(t, parts.Items, "translation.parts[]")
}

// WHY: a bilingual text field is a strict object with exactly the two configured language keys,
// both required strings and no extra keys — the shape every text field of the answer shares.
func requireBilingual(t *testing.T, node *wireSchema, name string) {
	t.Helper()
	if node == nil || node.Type != "object" {
		t.Fatalf("%s = %+v, want an object", name, node)
	}
	for _, lang := range []string{"en", "de"} {
		if node.Properties[lang] == nil || node.Properties[lang].Type != "string" {
			t.Errorf("%s.%s = %+v, want a string", name, lang, node.Properties[lang])
		}
		if !contains(node.Required, lang) {
			t.Errorf("%s required = %v, want it to contain %q", name, node.Required, lang)
		}
	}
	if !isFalse(node.Additional) {
		t.Errorf("%s additionalProperties must be false", name)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func isFalse(b *bool) bool { return b != nil && !*b }

// WHY: the happy path end to end — the text block's JSON resolves into the role-based answer the
// conductor consumes, through the shared parser.
func TestCompleteParsesTheStructuredAnswer(t *testing.T) {
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, answer))
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL))
	gotAnswer, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if !reflect.DeepEqual(gotAnswer, wantAnswer) {
		t.Errorf("answer = %+v, want %+v", gotAnswer, wantAnswer)
	}
}

// WHY: a response may carry blocks besides the text one (thinking, for models that think) — the
// answer is read from the text block and the others are ignored, wherever they sit.
func TestCompleteReadsTheTextBlockAmongOthers(t *testing.T) {
	var got capture
	body := messagesBody(t, "end_turn",
		map[string]any{"type": "thinking", "thinking": "hmm {\"verdict\":\"correct\"}", "signature": "sig"},
		textBlock(answer))
	srv := fakeAnthropic(t, &got, http.StatusOK, body)
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL))
	gotAnswer, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if !reflect.DeepEqual(gotAnswer, wantAnswer) {
		t.Errorf("answer = %+v, want the text block's answer %+v, not the thinking block's", gotAnswer, wantAnswer)
	}
}

// WHY: the project deleted every lenient parser — the grammar is the only validity guarantee, so a
// reply without a decodable verdict is a visible error and is never re-read by a fallback. Each
// case is a reply the grammar would have prevented; prose that merely mentions a verdict must not
// be rescued.
func TestCompleteFailsVisiblyOnAnUnusableAnswer(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"no content blocks", messagesBody(t, "end_turn")},
		{"empty text", okBody(t, "   ")},
		{"prose instead of JSON", okBody(t, "The verdict is wrong, you should say: Ich möchte ein Brot kaufen.")},
		{"JSON without a verdict", okBody(t, `{"guidance":{"feedback":{"en":"x","de":"y"}}}`)},
		{"JSON that is not an object", okBody(t, `["verdict","wrong"]`)},
		{"only a thinking block", messagesBody(t, "end_turn", map[string]any{"type": "thinking", "thinking": answer, "signature": "s"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got capture
			srv := fakeAnthropic(t, &got, http.StatusOK, tc.body)
			defer srv.Close()

			client := anthropic.New(testConfig(srv.URL))
			gotAnswer, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err == nil {
				t.Fatalf("Complete = %+v, want a visible error", gotAnswer)
			}
			if !strings.HasPrefix(err.Error(), "anthropic:") {
				t.Errorf("error = %q, want it to name the adapter", err)
			}
		})
	}
}

// WHY: the docs say to parse structured output only when stop_reason is end_turn — a refusal or
// the max_tokens limit can end a reply that does not match the schema, and a refusal can carry
// text that merely looks like an answer. Any other stop reason fails visibly and names the reason.
func TestCompleteFailsVisiblyOnAnAbnormalStopReason(t *testing.T) {
	for _, reason := range []string{"refusal", "max_tokens"} {
		t.Run(reason, func(t *testing.T) {
			var got capture
			srv := fakeAnthropic(t, &got, http.StatusOK, messagesBody(t, reason, textBlock(answer)))
			defer srv.Close()

			client := anthropic.New(testConfig(srv.URL))
			gotAnswer, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err == nil {
				t.Fatalf("Complete = %+v, want a visible error for stop_reason %q", gotAnswer, reason)
			}
			if !strings.Contains(err.Error(), reason) {
				t.Errorf("error = %q, want it to name the stop reason %q", err, reason)
			}
		})
	}
}

// WHY: the conductor publishes err.Error() into the TUI, so a non-200 error names the status and
// carries only a bounded excerpt of the body — and the API key, which a misbehaving proxy may echo
// back, never reaches the screen.
func TestCompleteRedactsAndBoundsAnErrorBody(t *testing.T) {
	cfg := anthropic.Config{Model: "m", APIKey: "sk-ant-secret-key-123", MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}
	body := `{"type":"error","error":{"type":"authentication_error","message":"invalid key sk-ant-secret-key-123"}} ` + strings.Repeat("padding sk-ant-secret-key-123 ", 500)
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusUnauthorized, body)
	defer srv.Close()
	cfg.BaseURL = srv.URL

	client := anthropic.New(cfg)
	_, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil {
		t.Fatal("Complete = nil error, want a failure for status 401")
	}
	msg := err.Error()
	if !strings.Contains(msg, "401") {
		t.Errorf("error = %q, want it to name the status", msg)
	}
	if !strings.Contains(msg, "authentication_error") {
		t.Errorf("error = %q, want the body excerpt to stay diagnosable", msg)
	}
	if strings.Contains(msg, "sk-ant-secret-key-123") || strings.Contains(msg, "sk-ant-secret") {
		t.Errorf("error = %q, want the API key redacted", msg)
	}
	if len(msg) > 1300 {
		t.Errorf("error is %d bytes, want a bounded excerpt", len(msg))
	}
}

// WHY: a body past the cap is a runaway or hostile payload and a half-read JSON must fail
// visibly instead of being parsed.
func TestCompleteRejectsAnOversizedResponse(t *testing.T) {
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, answer+strings.Repeat(" ", 600*1024)))
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL))
	_, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("Complete = %v, want a failure naming the exceeded cap", err)
	}
}

// WHY: the configured reasoning effort rides output_config.effort (low, medium, high, xhigh, max)
// verbatim, and an empty effort leaves the field off the wire so the API's own default stays in
// charge — the same contract the OpenAI adapter keeps for its knob.
func TestCompletePassesTheReasoningEffortThrough(t *testing.T) {
	for _, tc := range []struct{ name, effort string }{{"set", "low"}, {"unset", ""}} {
		t.Run(tc.name, func(t *testing.T) {
			var got capture
			srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, answer))
			defer srv.Close()

			cfg := testConfig(srv.URL)
			cfg.ReasoningEffort = tc.effort
			client := anthropic.New(cfg)
			if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript}); err != nil {
				t.Fatalf("Complete = %v, want the parsed answer", err)
			}
			if got.req.Output == nil {
				t.Fatal("output_config was not sent")
			}
			if got.req.Output.Effort != tc.effort {
				t.Errorf("output_config.effort = %q, want %q", got.req.Output.Effort, tc.effort)
			}
			var outputConfig map[string]json.RawMessage
			if err := json.Unmarshal(got.raw["output_config"], &outputConfig); err != nil {
				t.Fatalf("decode output_config: %v", err)
			}
			if _, present := outputConfig["effort"]; present != (tc.effort != "") {
				t.Errorf("effort present on the wire = %v, want %v", present, tc.effort != "")
			}
		})
	}
}

// WHY: a base URL configured with a trailing slash must not produce a double slash in the path.
func TestCompleteToleratesATrailingSlashInTheBaseURL(t *testing.T) {
	var got capture
	srv := fakeAnthropic(t, &got, http.StatusOK, okBody(t, answer))
	defer srv.Close()

	client := anthropic.New(testConfig(srv.URL + "/"))
	if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if got.path != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", got.path)
	}
}

// WHY: an empty base URL means the public Anthropic endpoint — the one default the adapter owns.
func TestDefaultBaseURLIsThePublicEndpoint(t *testing.T) {
	if anthropic.DefaultBaseURL != "https://api.anthropic.com" {
		t.Errorf("DefaultBaseURL = %q, want https://api.anthropic.com", anthropic.DefaultBaseURL)
	}
}

// WHY: the session checks ctx.Err() right after a Complete error, so a cancelled context must
// stay visible through the wrapped transport error (errors.Is), and the call must not hang.
func TestCompleteHonoursContextCancellation(t *testing.T) {
	arrived := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// WHY: Go's server only detects a client disconnect after the request body was consumed;
		// an undrained handler parks forever and hangs the deferred Server.Close.
		io.Copy(io.Discard, r.Body)
		close(arrived)
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	client := anthropic.New(testConfig(srv.URL))
	go func() {
		_, err := client.Complete(ctx, session.LLMRequest{Transcript: transcript})
		done <- err
	}()
	// WHY: a bounded wait — an adapter that never reaches the server must fail this test, not
	// hang the suite.
	select {
	case <-arrived:
	case err := <-done:
		t.Fatalf("Complete returned %v before the request reached the server", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the request never reached the server")
	}
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Complete = %v, want an error that wraps context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Complete did not return after the context was cancelled")
	}
}
