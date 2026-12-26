package integration

// WHY: the event stream is not the screen: only the wired program shows whether a cued sentence
// stays off it, and whether the speak key or an attempt brings it back.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	coffeeAnswer = `{"utterance":"interaction","verdict":"correct","verdict_category":"none","guidance":{"feedback":{"en":"Hello!","de":"Hallo!"},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"I would like a coffee, please.","de":"Ich möchte bitte einen Kaffee."},"parts":[]}}`
	teaAnswer    = `{"utterance":"attempt","verdict":"correct","verdict_category":"none","guidance":{"feedback":{"en":"Very good!","de":"Sehr gut!"},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"I would like a tea, please.","de":"Ich möchte bitte einen Tee."},"parts":[]}}`
	byeAnswer    = `{"utterance":"attempt","verdict":"correct","verdict_category":"none","guidance":{"feedback":{"en":"Well done!","de":"Gut gemacht!"},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"","de":""},"parts":[]}}`
)

// WHY: answers in order, so each turn of the walk has its own reply.
type sequenceLLM struct {
	mu      sync.Mutex
	answers []string
}

func (l *sequenceLLM) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.answers) == 0 {
		http.Error(w, "no answer left", http.StatusInternalServerError)
		return
	}
	body, err := json.Marshal(map[string]any{"choices": []any{map[string]any{
		"index": 0, "finish_reason": "stop",
		"message": map[string]string{"role": "assistant", "content": l.answers[0]},
	}}})
	if err != nil {
		http.Error(w, "bad answer", http.StatusInternalServerError)
		return
	}
	l.answers = l.answers[1:]
	_, _ = w.Write(body)
}

func TestRunHidesACuedSentenceUntilItIsAskedForOrTried(t *testing.T) {
	for name, keys := range map[string]string{
		"the speak key": "s",
		"an attempt":    "ich nehme einen Tee\r",
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(&sequenceLLM{answers: []string{coffeeAnswer, teaAnswer, byeAnswer}})
			defer srv.Close()
			keysR, keysW := io.Pipe()
			defer func() { _ = keysW.Close() }()
			frames := &syncBuffer{}

			done := startRun(runConfig(t, srv.URL),
				tea.WithInput(keysR),
				tea.WithOutput(frames),
				tea.WithWindowSize(shutdownWidth, shutdownHeight),
				tea.WithoutSignalHandler(),
			)
			typeKeys(keysW, "hello\r")
			awaitText(t, frames, "Ich möchte bitte einen Kaffee.")
			typeKeys(keysW, "ich möchte bitte einen Kaffee\r")
			awaitText(t, frames, "say it in German")
			awaitText(t, frames, "I would like a tea, please.")

			awaitText(t, frames, "new: Tee")
			if got := ansi.Strip(frames.String()); strings.Contains(strings.ReplaceAll(got, "new: Tee", ""), "Tee") {
				t.Errorf("frames = %q, want nothing of the cued sentence but its new word", got)
			}

			typeKeys(keysW, keys)
			awaitText(t, frames, "Ich möchte bitte einen Tee.")

			typeKeys(keysW, "q")
			if err := awaitRun(t, done, runReturnLimit); err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("run.Run = %v, want nil or the context error", err)
			}
		})
	}
}
