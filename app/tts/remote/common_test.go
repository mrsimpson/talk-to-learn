package remote_test

// WHY: an external test package on purpose — the tests use only the public API of the block
// (the constructors, Config, Synthesize) and the voice.TTS contract. Each provider's documented
// HTTP contract is spoken as JSON through httptest, so the tests pin the wire without tying
// themselves to one implementation.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/tts/remote"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

const (
	testKey   = "sk-tts-secret-key-123"
	fakeAudio = "RIFF....WAVEfake-audio-bytes"
)

// WHY: one captured exchange — what the fake provider endpoint really received.
type capture struct {
	method, path, query string
	header              http.Header
	body                []byte
}

func fakeProvider(t *testing.T, got *capture, status int, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*got = capture{method: r.Method, path: r.URL.EscapedPath(), query: r.URL.RawQuery, header: r.Header.Clone(), body: raw}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func testConfig(baseURL string) remote.Config {
	return remote.Config{
		APIKey:  testKey,
		BaseURL: baseURL,
		Voices:  map[string]string{"de": "voice-de", "en": "voice-en"},
	}
}

// WHY: the shared behaviours of both adapters run once per provider: the missing voice, the
// redacted and bounded error body and the cancellation are the same promise of the port.
type adapter struct {
	name string
	new  func(remote.Config) voice.TTS
}

var adapters = []adapter{
	{"elevenlabs", func(c remote.Config) voice.TTS { return remote.NewElevenLabs(c) }},
	{"openai-tts", func(c remote.Config) voice.TTS { return remote.NewOpenAI(c) }},
}

// WHY: a language without a voice is a visible error before any request leaves — the tutor never
// speaks with a guessed voice, and no text goes to a provider for a voice that does not exist.
func TestSynthesizeWithoutAVoiceForTheLanguageFailsVisibly(t *testing.T) {
	for _, a := range adapters {
		t.Run(a.name, func(t *testing.T) {
			var got capture
			srv := fakeProvider(t, &got, http.StatusOK, fakeAudio)
			defer srv.Close()

			_, err := a.new(testConfig(srv.URL)).Synthesize(context.Background(),
				voice.SynthesizeCommand{Text: "Bonjour", Language: "fr"})
			if err == nil {
				t.Fatal("Synthesize = nil error, want a failure for a language without a voice")
			}
			if !strings.Contains(err.Error(), `"fr"`) || !strings.Contains(err.Error(), "no voice configured") {
				t.Errorf("error = %q, want it to name the missing voice and the language", err)
			}
			if got.method != "" {
				t.Errorf("a request reached the provider (%s %s), want none", got.method, got.path)
			}
		})
	}
}

// WHY: the conductor publishes err.Error() into a failure event, so a body that echoes the key
// or runs for pages must never reach the screen: status named, key redacted, excerpt bounded.
func TestSynthesizeRedactsAndBoundsAnErrorBody(t *testing.T) {
	body := `{"detail":{"status":"invalid_api_key","message":"bad key ` + testKey + `"}} ` +
		strings.Repeat("padding "+testKey+" ", 500)
	for _, a := range adapters {
		t.Run(a.name, func(t *testing.T) {
			var got capture
			srv := fakeProvider(t, &got, http.StatusUnauthorized, body)
			defer srv.Close()

			audio, err := a.new(testConfig(srv.URL)).Synthesize(context.Background(),
				voice.SynthesizeCommand{Text: "Guten Tag.", Language: "de"})
			if err == nil {
				t.Fatal("Synthesize = nil error, want a failure for status 401")
			}
			if audio != nil {
				t.Errorf("audio = %d bytes, want none on a failure", len(audio))
			}
			msg := err.Error()
			if !strings.Contains(msg, "401") {
				t.Errorf("error = %q, want it to name the status", msg)
			}
			if !strings.Contains(msg, "invalid_api_key") {
				t.Errorf("error = %q, want the body excerpt to stay diagnosable", msg)
			}
			if strings.Contains(msg, testKey) || strings.Contains(msg, "sk-tts-secret") {
				t.Errorf("error = %q, want the API key redacted", msg)
			}
			if len(msg) > 1300 {
				t.Errorf("error is %d bytes, want a bounded excerpt", len(msg))
			}
		})
	}
}

// WHY: an empty 200 is a failed synthesis, not silence — the speaker would play nothing and the
// user would see nothing wrong.
func TestSynthesizeAnEmptyAudioBodyFailsVisibly(t *testing.T) {
	for _, a := range adapters {
		t.Run(a.name, func(t *testing.T) {
			var got capture
			srv := fakeProvider(t, &got, http.StatusOK, "")
			defer srv.Close()

			_, err := a.new(testConfig(srv.URL)).Synthesize(context.Background(),
				voice.SynthesizeCommand{Text: "Guten Tag.", Language: "de"})
			if err == nil {
				t.Fatal("Synthesize = nil error, want a failure for an empty audio body")
			}
		})
	}
}

// WHY: a cancelled run must surface the context error, never half-audio, and the call must not
// hang on a provider that never answers.
func TestSynthesizeHonoursContextCancellation(t *testing.T) {
	for _, a := range adapters {
		t.Run(a.name, func(t *testing.T) {
			arrived := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// WHY: Go's server only detects a client disconnect after the request body was
				// consumed; an undrained handler parks forever and hangs the deferred Close.
				_, _ = io.Copy(io.Discard, r.Body)
				close(arrived)
				<-r.Context().Done()
			}))
			defer srv.Close()

			ctx, cancel := context.WithCancel(context.Background())
			type result struct {
				audio []byte
				err   error
			}
			done := make(chan result, 1)
			client := a.new(testConfig(srv.URL))
			go func() {
				audio, err := client.Synthesize(ctx, voice.SynthesizeCommand{Text: "Guten Tag.", Language: "de"})
				done <- result{audio, err}
			}()
			select {
			case <-arrived:
			case r := <-done:
				t.Fatalf("Synthesize returned %v before the request reached the server", r.err)
			case <-time.After(5 * time.Second):
				t.Fatal("the request never reached the server")
			}
			cancel()

			select {
			case r := <-done:
				if !errors.Is(r.err, context.Canceled) {
					t.Errorf("Synthesize = %v, want an error that wraps context.Canceled", r.err)
				}
				if r.audio != nil {
					t.Errorf("audio = %d bytes, want none on a cancelled call", len(r.audio))
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Synthesize did not return after the context was cancelled")
			}
		})
	}
}
