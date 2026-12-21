package openai_test

// WHY: an external test package on purpose — the tests use only the public API of the block
// (openai.New, openai.Config, Complete) and the session.LLM contract. The wire format is
// spoken as JSON here, not through wire.go's Go types, so the tests pin the HTTP contract
// (if-openai-api) without tying themselves to one implementation's type names.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the whole point of this block — *Client must satisfy the session's LLM port, so the
// tree fails to build the moment the adapter drifts from the contract.
var _ session.LLM = (*openai.Client)(nil)

const transcript = "Ich möchte ein Brot kaufen"

// WHY: the wire answer is the nested bilingual shape the grammar enforces — the verdict, the
// guidance layer (feedback + scenario, each in both languages), and the practice layer (the full
// sentence in both languages plus word glosses). The text keys are the configured ISO codes
// (en/de), resolved by the adapter into the mother-tongue and target roles.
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

// WHY: the test-side mirror of the wire vocabulary it needs — minimal on purpose, and it
// doubles as the decoder for the captured request, so the request is asserted as JSON the
// server really receives.
type wireChatMessage struct {
	Role             string `json:"role"`
	Content          string `json:"content"`
	ReasoningContent string `json:"reasoning_content,omitempty"`
}

type wireChatRequest struct {
	Model          string              `json:"model"`
	Messages       []wireChatMessage   `json:"messages"`
	Temperature    *float64            `json:"temperature"`
	ResponseFormat *wireResponseFormat `json:"response_format"`
}

// WHY: the test-side mirror of the response_format schema — recursive because the answer schema
// nests (guidance and translation are objects, translation.parts is an array of objects). The
// test decodes the request's schema as JSON and asserts against the nested structure, pinning the
// wire contract without importing the adapter's own schema types.
type wireSchema struct {
	Type       string                 `json:"type"`
	Enum       []string               `json:"enum"`
	Properties map[string]*wireSchema `json:"properties"`
	Required   []string               `json:"required"`
	Additional *bool                  `json:"additionalProperties"`
	Items      *wireSchema            `json:"items"`
}

type wireResponseFormat struct {
	Type       string `json:"type"`
	JSONSchema struct {
		Name   string      `json:"name"`
		Strict bool        `json:"strict"`
		Schema *wireSchema `json:"schema"`
	} `json:"json_schema"`
}

type wireChatResponse struct {
	Choices []struct {
		Index        int             `json:"index"`
		Message      wireChatMessage `json:"message"`
		FinishReason string          `json:"finish_reason"`
	} `json:"choices"`
}

// WHY: temperature is a pointer so the test can tell "sent as 0" apart from "not sent" — an
// omitted field decodes to 0 too, and the D7 decision (temperature 0) requires the former.
func TestCompleteSendsAnOpenAICompatibleRequest(t *testing.T) {
	var got wireChatRequest
	var gotMethod, gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotAuth = r.Header.Get("Authorization")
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

	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, want %q", gotPath, "/chat/completions")
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer test-key")
	}
	if got.Model != "test-model" {
		t.Errorf("model = %q, want the configured %q", got.Model, "test-model")
	}
	if got.Temperature == nil {
		t.Error("temperature was not sent: D7 requires temperature 0, not the server default")
	} else if *got.Temperature != 0 {
		t.Errorf("temperature = %v, want 0", *got.Temperature)
	}
	if len(got.Messages) != 2 {
		t.Fatalf("messages = %+v, want exactly a system and a user message", got.Messages)
	}
	sys, user := got.Messages[0], got.Messages[1]
	if sys.Role != "system" || user.Role != "user" {
		t.Errorf("message roles = %q, %q, want \"system\" then \"user\"", sys.Role, user.Role)
	}
	if !strings.Contains(sys.Content, "verdict") {
		t.Errorf("system message = %q, want it to request the structured verdict JSON", sys.Content)
	}
	if !strings.Contains(user.Content, transcript) {
		t.Errorf("user message = %q, want it to carry the transcript %q", user.Content, transcript)
	}
}

// WHY: structured output via the OpenAI response_format (the user's idea, live run 5): the
// server enforces the answer schema with grammar-constrained decoding — omlx compiles an xgrammar
// grammar for it — so the model cannot drift into prose and "no structured verdict JSON" is
// eliminated at the source, not guessed after. The schema is the nested answer the machine
// consumes (verdict enum, the guidance layer, the practice layer), strict, every key required,
// and sent on every request. The bilingual text fields are keyed by the configured ISO codes, so
// the schema is language data, never a hardcoded pair.
func TestCompleteRequestsStructuredVerdictOutput(t *testing.T) {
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

	rf := got.ResponseFormat
	if rf == nil {
		t.Fatal("response_format was not sent: the server must enforce the answer schema")
	}
	if rf.Type != "json_schema" {
		t.Errorf("response_format type = %q, want json_schema", rf.Type)
	}
	if !rf.JSONSchema.Strict {
		t.Error("response_format strict is not set: the schema must be enforced, not best-effort")
	}
	sc := rf.JSONSchema.Schema
	if sc.Type != "object" {
		t.Fatalf("schema type = %q, want object", sc.Type)
	}
	if enum := sc.Properties["verdict"].Enum; len(enum) != 2 || enum[0] != "correct" || enum[1] != "wrong" {
		t.Errorf("verdict enum = %v, want [correct wrong]", enum)
	}
	for _, key := range []string{"verdict", "guidance", "translation"} {
		if !schemaHas(sc.Required, key) {
			t.Errorf("required = %v, want it to contain %q", sc.Required, key)
		}
	}
	if !schemaIsFalse(sc.Additional) {
		t.Error("top-level additionalProperties must be false: the strict schema allows no extra keys")
	}
	// WHY: guidance is the instruction layer — feedback and scenario, each a bilingual object.
	guidance := sc.Properties["guidance"]
	if guidance == nil || guidance.Type != "object" {
		t.Fatalf("guidance = %+v, want an object", guidance)
	}
	requireBilingual(t, guidance.Properties["feedback"], "guidance.feedback")
	requireBilingual(t, guidance.Properties["scenario"], "guidance.scenario")
	// WHY: translation is the practice layer — full is bilingual, parts is an array of bilingual.
	translation := sc.Properties["translation"]
	if translation == nil || translation.Type != "object" {
		t.Fatalf("translation = %+v, want an object", translation)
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
		if !schemaHas(node.Required, lang) {
			t.Errorf("%s required = %v, want it to contain %q", name, node.Required, lang)
		}
	}
	if !schemaIsFalse(node.Additional) {
		t.Errorf("%s additionalProperties must be false: the strict schema allows no extra keys", name)
	}
}

func schemaHas(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func schemaIsFalse(b *bool) bool { return b != nil && !*b }

// WHY: the correction loop's near-miss path sends a judge request (LLMRequest.Target set). The
// adapter must switch to the lenient repeat-judgment prompt — the strict scenario prompt would
// reject the very natural variations the judge exists to accept — carry both the target and the
// repeat in the user message, and send no history (the judge compares the repeat to the target,
// not to the scenario). One response object holds the verdict and the reaction.
func TestCompleteJudgeRequestUsesTheRepeatJudgmentPrompt(t *testing.T) {
	var got wireChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, chatResponseBody(t, `{"verdict":"correct","guidance":{"feedback":{"en":"Very good! Exactly right.","de":"Sehr gut! Genau richtig."},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`, ""))
	}))
	defer srv.Close()

	client := openai.New(testConfig(srv.URL))
	gotAnswer, err := client.Complete(context.Background(), session.LLMRequest{
		Transcript: "Ich gehe nach Hause bitte",
		Target:     "Ich gehe nach Hause.",
	})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed judge answer", err)
	}
	if gotAnswer.Verdict != "correct" || gotAnswer.Guidance.Feedback.MotherTongue != "Very good! Exactly right." {
		t.Errorf("answer = %+v, want the judge's correct verdict and reaction", gotAnswer)
	}

	if len(got.Messages) != 2 {
		t.Fatalf("messages = %+v, want exactly a system and a user message: the judge gets no history", got.Messages)
	}
	sys, user := got.Messages[0], got.Messages[1]
	if sys.Role != "system" || user.Role != "user" {
		t.Errorf("message roles = %q, %q, want \"system\" then \"user\"", sys.Role, user.Role)
	}
	if !strings.Contains(sys.Content, "correction loop") {
		t.Errorf("system message = %q, want the lenient repeat-judgment prompt", sys.Content)
	}
	if strings.Contains(sys.Content, "scenario") {
		t.Errorf("system message = %q, want the judge prompt, not the strict scenario tutor", sys.Content)
	}
	if !strings.Contains(user.Content, "Ich gehe nach Hause.") || !strings.Contains(user.Content, "Ich gehe nach Hause bitte") {
		t.Errorf("user message = %q, want it to carry both the target and the repeat", user.Content)
	}
}

// WHY: the user's refinement (live run 4, 2026-12-18): a mother-tongue utterance during
// correcting — a question about the language or the practice, a request for another situation, a
// complaint — is an interaction, not a failed repeat. The judge must answer it (verdict correct +
// an answering reply) instead of forcing another target repeat; the machine's existing
// judging+correct path already speaks the reply and returns to listening. Live run 4 showed the
// opposite: two English utterances were each treated as failed repeats, the target re-spoken
// twice, and the learner stuck.
func TestCompleteJudgePromptTreatsMotherTongueAsInteractions(t *testing.T) {
	var got wireChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, chatResponseBody(t, `{"verdict":"correct","guidance":{"feedback":{"en":"Of course — we practise at the airport now.","de":"Natürlich — wir üben jetzt am Flughafen."},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`, ""))
	}))
	defer srv.Close()

	client := openai.New(testConfig(srv.URL))
	if _, err := client.Complete(context.Background(), session.LLMRequest{
		Transcript: "can't you just give me another travel destination?",
		Target:     "Ich möchte nach Kärnten fahren.",
	}); err != nil {
		t.Fatalf("Complete = %v, want the parsed judge answer", err)
	}
	if len(got.Messages) == 0 || got.Messages[0].Role != "system" {
		t.Fatalf("messages = %+v, want a system message first", got.Messages)
	}
	sys := got.Messages[0].Content
	for _, want := range []string{"mother tongue is English", "interaction, not an error", "answer it in the feedback"} {
		if !strings.Contains(sys, want) {
			t.Errorf("judge system message = %q, want it to contain %q", sys, want)
		}
	}
}

// WHY: the user's refinement (live run 3, 2026-12-18): mother-tongue utterances must still be
// interpreted — the learner may question the learning process ("why einen?", "what does that
// mean?") — so the scenario prompt treats them as interactions to answer, not target-language
// errors to correct, and the strict verdict applies to the practice sentences. The unit pin
// holds the rule in the prompt; the model's actual behaviour is a live-run watch item.
func TestCompleteScenarioPromptTreatsMotherTongueUtterancesAsInteractions(t *testing.T) {
	var got wireChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, chatResponseBody(t, `{"verdict":"correct","guidance":{"feedback":{"en":"Very good!","de":"Sehr gut!"},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`, ""))
	}))
	defer srv.Close()

	client := openai.New(testConfig(srv.URL))
	if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: "why is it einen Kaffee?"}); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if len(got.Messages) == 0 || got.Messages[0].Role != "system" {
		t.Fatalf("messages = %+v, want a system message first", got.Messages)
	}
	sys := got.Messages[0].Content
	for _, want := range []string{"interactions", "answer them in the guidance", "practice sentences strictly"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system message = %q, want it to contain %q", sys, want)
		}
	}
}

func TestCompleteParsesTheStructuredAnswer(t *testing.T) {
	srv := serve(t, http.StatusOK, chatResponseBody(t, answer, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if !reflect.DeepEqual(got, wantAnswer) {
		t.Errorf("Complete = %+v, want %+v", got, wantAnswer)
	}
}

// WHY: a real thinking model wraps the answer, hides it in prose, fills the token budget with
// reasoning or returns nothing at all — every variant that still carries the JSON must parse,
// every variant that carries no JSON must fail visibly and never guess a verdict.
func TestCompleteToleratesWhatRealModelsSend(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		reasoning string
		wantErr   bool
	}{
		{"plain json", answer, "", false},
		{"markdown fenced", "```json\n" + answer + "\n```", "", false},
		{"json in prose", "Sure — the learner was close. " + answer + " Keep practicing.", "", false},
		{"reasoning content ignored", answer, "First the article, then the verb, then the dative case...", false},
		{"empty content", "", "", true},
		{"unparseable prose", "I think the learner was almost right, but I am not sure.", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := serve(t, http.StatusOK, chatResponseBody(t, tc.content, tc.reasoning))
			client := openai.New(testConfig(srv.URL))

			got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Complete = %+v, nil: this content carries no structured answer; the failure must be visible, never a guessed verdict", got)
				}
				if !reflect.DeepEqual(got, session.LLMAnswer{}) {
					t.Errorf("answer = %+v, want the zero answer: on error the session falls back, a partial answer would confuse it", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Complete = %v, want the parsed answer", err)
			}
			if !reflect.DeepEqual(got, wantAnswer) {
				t.Errorf("Complete = %+v, want %+v", got, wantAnswer)
			}
		})
	}
}

// WHY: the adapter does not judge — the machine owns the rules and treats an unknown verdict
// as malformed, so an unexpected verdict string passes through untouched.
func TestCompletePassesAnUnknownVerdictThroughUnjudged(t *testing.T) {
	// WHY: the same nested answer as the parse pin, with the verdict swapped to an unknown value —
	// the adapter must hand it through untouched, judging the verdict being the machine's job.
	content := strings.Replace(answer, `"verdict":"wrong"`, `"verdict":"maybe"`, 1)
	srv := serve(t, http.StatusOK, chatResponseBody(t, content, ""))
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err != nil {
		t.Fatalf("Complete = %v, want no error: judging the verdict is the machine's job", err)
	}
	want := wantAnswer
	want.Verdict = "maybe"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Complete = %+v, want %+v", got, want)
	}
}

func TestCompleteFailsWithTheHTTPStatus(t *testing.T) {
	tests := []struct {
		name   string
		status int
	}{
		{"unauthorized", http.StatusUnauthorized},
		{"server error", http.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := serve(t, tc.status, `{"error":"boom"}`)
			client := openai.New(testConfig(srv.URL))

			got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err == nil {
				t.Fatalf("Complete = %+v, nil: HTTP %d must fail visibly", got, tc.status)
			}
			if !strings.Contains(err.Error(), fmt.Sprintf("%d", tc.status)) {
				t.Errorf("error = %q, want it to carry the status %d", err, tc.status)
			}
			if !reflect.DeepEqual(got, session.LLMAnswer{}) {
				t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
			}
		})
	}
}

func TestCompleteStopsWhenTheContextIsDone(t *testing.T) {
	t.Run("cancelled", func(t *testing.T) {
		arrived := make(chan struct{})
		srv := blockingServer(arrived)
		defer srv.Close()
		client := openai.New(testConfig(srv.URL))

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := client.Complete(ctx, session.LLMRequest{Transcript: transcript})
			done <- err
		}()

		select {
		case <-arrived:
		case <-time.After(5 * time.Second):
			t.Fatal("the server never saw the request")
		}
		cancel()

		if err := awaitDone(t, done); !errors.Is(err, context.Canceled) {
			t.Errorf("Complete = %v, want the context error (context.Canceled)", err)
		}
	})

	t.Run("deadline", func(t *testing.T) {
		arrived := make(chan struct{})
		srv := blockingServer(arrived)
		defer srv.Close()
		client := openai.New(testConfig(srv.URL))

		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := client.Complete(ctx, session.LLMRequest{Transcript: transcript})
			done <- err
		}()

		if err := awaitDone(t, done); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Complete = %v, want the context error (context.DeadlineExceeded)", err)
		}
	})
}

// WHY: the config is plain data (design rule: no engine types, channels or callbacks in a
// contract), so every field must stay a simple string.
func TestConfigIsPlainData(t *testing.T) {
	ct := reflect.TypeOf(openai.Config{})
	if ct.Kind() != reflect.Struct {
		t.Fatalf("Config is %s, want a struct", ct.Kind())
	}
	for i := range ct.NumField() {
		f := ct.Field(i)
		if f.Type.Kind() != reflect.String {
			t.Errorf("Config.%s has kind %s, want string: the config is plain data", f.Name, f.Type.Kind())
		}
	}
	cfg := openai.Config{BaseURL: "http://127.0.0.1:8000/v1", Model: "test-model", APIKey: "test-key"}
	if cfg.BaseURL == "" || cfg.Model == "" || cfg.APIKey == "" {
		t.Errorf("Config = %+v, want the BaseURL, Model and APIKey fields to be usable", cfg)
	}
}

func testConfig(baseURL string) openai.Config {
	return openai.Config{BaseURL: baseURL, Model: "test-model", APIKey: "test-key", MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}
}

// WHY: the language pair is locked in as configuration (Key Decisions, 2026-12-18): the
// scenario prompt must state the pair — the model needs to know the learner's mother tongue
// (F1: an English scenario statement is the learner directing the conversation, and the live
// run showed the tutor must then still give the German sentence to practise) and the target
// language it teaches. Both fields flow from configuration — no hardcoded pair.
func TestCompleteAnchorsTheLanguagePair(t *testing.T) {
	for _, tc := range []struct{ name, mother, target string }{
		{"the MVP pair", "English", "German"},
		{"another target", "English", "French"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got wireChatRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Errorf("decode request body: %v", err)
				}
				w.WriteHeader(http.StatusOK)
				io.WriteString(w, chatResponseBody(t, `{"verdict":"correct","target":"","reply":"Sehr gut!"}`, ""))
			}))
			defer srv.Close()

			cfg := testConfig(srv.URL)
			cfg.MotherTongue = tc.mother
			cfg.TargetLanguage = tc.target
			client := openai.New(cfg)
			if _, err := client.Complete(context.Background(), session.LLMRequest{Transcript: "Hi there."}); err != nil {
				t.Fatalf("Complete = %v, want the parsed answer", err)
			}

			if len(got.Messages) == 0 || got.Messages[0].Role != "system" {
				t.Fatalf("messages = %+v, want a system message first", got.Messages)
			}
			sys := got.Messages[0].Content
			for _, want := range []string{
				"strict " + tc.target + " tutor",
				"mother tongue is " + tc.mother,
			} {
				if !strings.Contains(sys, want) {
					t.Errorf("system message = %q, want it to contain %q", sys, want)
				}
			}
		})
	}
}

// WHY: the judge prompt teaches the same target language as the scenario prompt — a locked pair
// must not leave the correction loop with a hardcoded one.
func TestCompleteJudgePromptAnchorsTheTarget(t *testing.T) {
	var got wireChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, chatResponseBody(t, `{"verdict":"correct","reply":"Sehr gut!"}`, ""))
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.TargetLanguage = "French"
	client := openai.New(cfg)
	if _, err := client.Complete(context.Background(), session.LLMRequest{
		Transcript: "Je vais à la maison",
		Target:     "Je vais à la maison.",
	}); err != nil {
		t.Fatalf("Complete = %v, want the parsed judge answer", err)
	}
	if len(got.Messages) == 0 || got.Messages[0].Role != "system" {
		t.Fatalf("messages = %+v, want a system message first", got.Messages)
	}
	if !strings.Contains(got.Messages[0].Content, "French tutor in a correction loop") {
		t.Errorf("judge system message = %q, want the target language anchored", got.Messages[0].Content)
	}
}

func serve(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// WHY: the handler parks until the client gives up — that is the only way to observe what the
// adapter does when the server never responds; r.Context() ends when the client disconnects,
// so the server never leaks the request. The body must be drained first, though: Go's server
// only detects a disconnect after the request body was consumed, and an undrained handler
// parks forever — hanging the deferred httptest.Server.Close() and the whole suite.
func blockingServer(arrived chan struct{}) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		close(arrived)
		<-r.Context().Done()
	}))
	return srv
}

func chatResponseBody(t *testing.T, content, reasoning string) string {
	t.Helper()
	resp := wireChatResponse{
		Choices: []struct {
			Index        int             `json:"index"`
			Message      wireChatMessage `json:"message"`
			FinishReason string          `json:"finish_reason"`
		}{{
			Index:        0,
			Message:      wireChatMessage{Role: "assistant", Content: content, ReasoningContent: reasoning},
			FinishReason: "stop",
		}},
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("build fake response: %v", err)
	}
	return string(raw)
}

// WHY: the watchdog only turns a hang into a test failure instead of hanging the suite.
func awaitDone(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Complete did not return: the adapter hangs")
		return nil
	}
}
