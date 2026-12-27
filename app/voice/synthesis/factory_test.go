package synthesis_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/voice/synthesis"
	"github.com/mrsimpson/talk-to-learn/app/voice/tts"
)

// WHY: the remote providers are chosen by name and reach their real adapters — a request lands
// on the provider's endpoint, so the stub that failed every call is gone.
func TestNewBuildsTheRemoteAdapters(t *testing.T) {
	for _, provider := range []string{"elevenlabs", "openai-tts"} {
		t.Run(provider, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				_, _ = w.Write([]byte("RIFF-audio"))
			}))
			defer srv.Close()

			speaker := synthesis.New(synthesis.Config{
				Provider: provider, APIKey: "k", Endpoint: srv.URL,
				Voices: map[string]string{"de": "voice-de"},
			})
			audio, err := speaker.Synthesize(context.Background(), tts.SynthesizeCommand{Text: "Hallo", Language: "de"})
			if err != nil {
				t.Fatalf("Synthesize: %v", err)
			}
			if string(audio) != "RIFF-audio" || hits.Load() != 1 {
				t.Errorf("audio = %q after %d requests, want the provider's bytes after one", audio, hits.Load())
			}
		})
	}
}

// WHY: the remote voice map is the plain language → voice id map; a language without a voice
// fails visibly instead of falling back.
func TestNewRemoteAdapterFailsVisiblyForALanguageWithoutAVoice(t *testing.T) {
	speaker := synthesis.New(synthesis.Config{Provider: "openai-tts", APIKey: "k", Voices: map[string]string{"de": "alloy"}})
	_, err := speaker.Synthesize(context.Background(), tts.SynthesizeCommand{Text: "Hi", Language: "en"})
	if err == nil || !strings.Contains(err.Error(), "no voice configured") {
		t.Errorf("Synthesize error = %v, want a missing-voice failure", err)
	}
}

// WHY: an unknown provider is a misconfiguration, never a silent fallback to another engine.
func TestNewUnknownProviderFailsVisibly(t *testing.T) {
	speaker := synthesis.New(synthesis.Config{Provider: "nope"})
	_, err := speaker.Synthesize(context.Background(), tts.SynthesizeCommand{Text: "Hi", Language: "en"})
	if err == nil || !strings.Contains(err.Error(), `unknown provider "nope"`) {
		t.Errorf("Synthesize error = %v, want an unknown-provider failure", err)
	}
}
