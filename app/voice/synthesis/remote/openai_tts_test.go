package remote_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/voice/synthesis/remote"
	"github.com/mrsimpson/talk-to-learn/app/voice/tts"
)

// WHY: the compile pin from outside the package — the factory's return type can never drift.
var _ tts.TTS = (*remote.OpenAI)(nil)

type openAIBody struct {
	Model          string `json:"model"`
	Input          string `json:"input"`
	Voice          string `json:"voice"`
	ResponseFormat string `json:"response_format"`
}

// WHY: OpenAI's documented Create speech endpoint (POST /v1/audio/speech): Bearer auth, a JSON
// body with model, input, voice and response_format. WAV is requested because the playback chain
// hands the bytes to afplay as a .wav file, the same container piper delivers.
func TestOpenAISynthesizeSendsTheDocumentedRequest(t *testing.T) {
	var got capture
	srv := fakeProvider(t, &got, http.StatusOK, fakeAudio)
	defer srv.Close()

	// WHY: the profile's endpoint (https://api.openai.com/v1) carries the version, so the base
	// does too and the adapter appends only /audio/speech.
	cfg := testConfig(srv.URL + "/v1")
	audio, err := remote.NewOpenAI(cfg).Synthesize(context.Background(),
		tts.SynthesizeCommand{Text: "Guten Tag.", Language: "de"})
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if string(audio) != fakeAudio {
		t.Errorf("audio = %q, want the provider's bytes verbatim", audio)
	}
	if got.method != http.MethodPost || got.path != "/v1/audio/speech" {
		t.Errorf("request = %s %s, want POST /v1/audio/speech", got.method, got.path)
	}
	if v := got.header.Get("Authorization"); v != "Bearer "+testKey {
		t.Errorf("Authorization = %q, want the configured key as a Bearer token", v)
	}
	if v := got.header.Get("Content-Type"); v != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", v)
	}
	var body openAIBody
	if err := json.Unmarshal(got.body, &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	want := openAIBody{Model: "gpt-4o-mini-tts", Input: "Guten Tag.", Voice: "voice-de", ResponseFormat: "wav"}
	if body != want {
		t.Errorf("body = %+v, want %+v", body, want)
	}
}

// WHY: the language picks the voice, and a configured model overrides the default — the default
// model is scheduled for shutdown, so the override is the way out.
func TestOpenAISynthesizePicksTheVoiceOfTheLanguageAndTheConfiguredModel(t *testing.T) {
	var got capture
	srv := fakeProvider(t, &got, http.StatusOK, fakeAudio)
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.Model = "tts-1"
	if _, err := remote.NewOpenAI(cfg).Synthesize(context.Background(),
		tts.SynthesizeCommand{Text: "Good day.", Language: "en"}); err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	var body openAIBody
	_ = json.Unmarshal(got.body, &body)
	if body.Voice != "voice-en" || body.Model != "tts-1" {
		t.Errorf("body = %+v, want the English voice and the configured model", body)
	}
}
