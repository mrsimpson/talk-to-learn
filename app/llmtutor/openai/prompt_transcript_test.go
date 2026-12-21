package openai_test

// WHY: the user's live test surfaced two tutor behaviors the prompts left open. First: the
// transcript comes from speech recognition, which sets letter case and punctuation artificially
// — words exist in two cases ("Zahlen" the digits, "zahlen" to pay) and the recognizer cannot
// hear which was meant — so case and punctuation are never something to correct or mark wrong.
// Second: the learner sometimes voices a line that belongs to the other character in the scenario
// (what the waitress said) instead of their own part; the tutor must explain the perspective
// shift and give that other person's sentence as the practice sentence to repeat. This file pins
// only these rules; the scenario, language and correction pins stay in their own files.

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

func newCapturingServer(t *testing.T, got *wireChatRequest) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(got); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, chatResponseBody(t, answer, ""))
	}))
}

func systemMessageOf(t *testing.T, req session.LLMRequest) string {
	t.Helper()
	var got wireChatRequest
	srv := newCapturingServer(t, &got)
	defer srv.Close()

	client := openai.New(testConfig(srv.URL))
	if _, err := client.Complete(context.Background(), req); err != nil {
		t.Fatalf("Complete = %v, want the parsed answer", err)
	}
	if len(got.Messages) != 2 {
		t.Fatalf("messages = %+v, want exactly a system and a user message", got.Messages)
	}
	if got.Messages[0].Role != "system" {
		t.Fatalf("first message role = %q, want \"system\"", got.Messages[0].Role)
	}
	return got.Messages[0].Content
}

// WHY: this exact substring is the stable contract between RED and GREEN — the live test showed
// the tutor correcting case and punctuation the learner never produced by hand.
func TestScenarioPromptTreatsCaseAndPunctuationAsTranscriptArtifacts(t *testing.T) {
	sys := systemMessageOf(t, session.LLMRequest{Transcript: transcript})
	for _, want := range []string{
		"comes from speech recognition",
		"never mark the verdict wrong for case or punctuation",
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("system message = %q, want it to contain %q: case and punctuation are artifacts of the transcription, never errors", sys, want)
		}
	}
}

// WHY: the perspective shift is a role mix-up, not a language error — but the learner must still
// end up repeating the other person's sentence, which only the wrong-verdict path (feedback plus
// the target to repeat) delivers.
func TestScenarioPromptExplainsAPerspectiveShiftWhenTheLearnerVoicesTheOtherCharacter(t *testing.T) {
	sys := systemMessageOf(t, session.LLMRequest{Transcript: transcript})
	for _, want := range []string{
		"belongs to the other character",
		"the practice sentence the learner repeats",
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("system message = %q, want it to contain %q: the tutor explains the shift and gives the other person's sentence to repeat", sys, want)
		}
	}
}

// WHY: the judge already allowed punctuation differences; the live test showed case missing from
// the tolerance — a repeat that differs only in case is the same sentence to the recognizer.
func TestJudgePromptTreatsLetterCaseAsAnArtifactToo(t *testing.T) {
	sys := systemMessageOf(t, session.LLMRequest{
		Transcript: "Ich möchte ein Brot kaufen",
		Target:     "Ich möchte ein Brot kaufen.",
	})
	if !strings.Contains(sys, "differences in letter case or punctuation") {
		t.Errorf("judge system message = %q, want the tolerance to name letter case beside punctuation", sys)
	}
}
