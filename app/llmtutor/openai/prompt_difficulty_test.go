package openai_test

// WHY: M4 adaptation loop — the capability model's constraints must shape the reply before it
// is generated, not only after: the scenario prompt carries the learner's level, the sentence
// length cap and the known vocabulary, so the model writes within the difficulty target from
// the start. The difficulty rides the request as session.Difficulty — the adapter reads it
// without importing the learner package (the LLM adapters require if-llm only).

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

func TestSystemMessageCarriesTheDifficultyConstraints(t *testing.T) {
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
		Transcript: transcript,
		Difficulty: session.Difficulty{Level: "A1", MaxSentenceWords: 6},
	}
	if _, err := client.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	sys := got.Messages[0]
	if sys.Role != "system" {
		t.Fatalf("first message role = %q, want \"system\"", sys.Role)
	}
	for _, want := range []string{"CEFR level A1", "at most 6 words"} {
		if !strings.Contains(sys.Content, want) {
			t.Errorf("system message = %q, want it to carry the difficulty constraint %q", sys.Content, want)
		}
	}
}

// WHY: the learned vocabulary is no longer part of the prompt — it grew without bound and the
// learner moved it to a file beside the database. The prompt must not carry a word list, so the
// guidance never says "already knows" however large the learner's vocabulary is.
func TestSystemMessageCarriesNoVocabularyList(t *testing.T) {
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
		Transcript: transcript,
		Difficulty: session.Difficulty{Level: "A1", MaxSentenceWords: 6},
	}
	if _, err := client.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if strings.Contains(got.Messages[0].Content, "already knows") {
		t.Errorf("system message = %q, want no vocabulary list: the learned words live in a file, not the prompt", got.Messages[0].Content)
	}
}

// WHY: a request that carries no difficulty — a hand-built one in a test, or a judge request —
// must produce the plain prompt: no level, no word cap, no vocabulary list.
func TestSystemMessageWithoutDifficultyCarriesNoConstraints(t *testing.T) {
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

	sys := got.Messages[0]
	for _, unwanted := range []string{"CEFR level", "at most", "already knows"} {
		if strings.Contains(sys.Content, unwanted) {
			t.Errorf("system message = %q, want no difficulty guidance for a request without difficulty (found %q)", sys.Content, unwanted)
		}
	}
}

// WHY: difficulty is scenario guidance only — the judge compares a repeat against the target it
// was given and needs no difficulty constraints, even from a request that carries both.
func TestJudgePromptCarriesNoDifficulty(t *testing.T) {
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
		Transcript: transcript,
		Target:     "Ich möchte ein Brot kaufen.",
		Difficulty: session.Difficulty{Level: "A1", MaxSentenceWords: 6, Vocabulary: []string{"brot"}},
	}
	if _, err := client.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	sys := got.Messages[0]
	if strings.Contains(sys.Content, "CEFR level") {
		t.Errorf("judge system message = %q, want no difficulty guidance: a repeat is judged against its target", sys.Content)
	}
}

// WHY: the adaptation loop's bounded regeneration — when the request carries a rejected target,
// the scenario prompt must tell the model to replace that too-long sentence with one within the
// difficulty target. Without the hint the regeneration re-asks the same question and the model,
// at temperature 0, would answer it the same way.
func TestSystemMessageCarriesTheRegenerationHint(t *testing.T) {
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
	rejected := "Ich möchte heute ein ganz frisches Brot kaufen"
	req := session.LLMRequest{
		Transcript:     transcript,
		Difficulty:     session.Difficulty{Level: "A1", MaxSentenceWords: 6},
		RejectedTarget: rejected,
	}
	if _, err := client.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	sys := got.Messages[0]
	if !strings.Contains(sys.Content, rejected) {
		t.Errorf("system message = %q, want it to carry the rejected sentence %q so the model knows what to replace", sys.Content, rejected)
	}
	if !strings.Contains(sys.Content, "within the difficulty target") {
		t.Errorf("system message = %q, want the regeneration to ask for a sentence within the difficulty target", sys.Content)
	}
}

// WHY: a first attempt carries no rejected target, so the prompt must stay plain — the
// regeneration hint belongs only to the bounded regeneration, never to the first ask.
func TestSystemMessageWithoutRejectedTargetCarriesNoRegenerationHint(t *testing.T) {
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
		Transcript: transcript,
		Difficulty: session.Difficulty{Level: "A1", MaxSentenceWords: 6},
	}
	if _, err := client.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}

	if strings.Contains(got.Messages[0].Content, "was rejected") {
		t.Errorf("system message = %q, want no regeneration hint on a first attempt", got.Messages[0].Content)
	}
}
