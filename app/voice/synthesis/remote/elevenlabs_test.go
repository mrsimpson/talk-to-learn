package remote_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/voice/synthesis/remote"
	"github.com/mrsimpson/talk-to-learn/app/voice/tts"
)

// WHY: the whole point of the block — *ElevenLabs must satisfy the if-tts port from outside the
// package too, so the factory's return type can never drift.
var _ tts.TTS = (*remote.ElevenLabs)(nil)

// WHY: ElevenLabs' documented Convert endpoint (POST /v1/text-to-speech/{voice_id}): the voice id
// rides in the path, the key in the xi-api-key header, the text and model id in the JSON body,
// and the audio container in the output_format query. WAV is requested because the playback
// chain hands the bytes to afplay as a .wav file, the same container piper delivers.
func TestElevenLabsSynthesizeSendsTheDocumentedRequest(t *testing.T) {
	var got capture
	srv := fakeProvider(t, &got, http.StatusOK, fakeAudio)
	defer srv.Close()

	audio, err := remote.NewElevenLabs(testConfig(srv.URL)).Synthesize(context.Background(),
		tts.SynthesizeCommand{Text: "Guten Tag.", Language: "de"})
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if string(audio) != fakeAudio {
		t.Errorf("audio = %q, want the provider's bytes verbatim", audio)
	}
	if got.method != http.MethodPost || got.path != "/v1/text-to-speech/voice-de" {
		t.Errorf("request = %s %s, want POST /v1/text-to-speech/voice-de", got.method, got.path)
	}
	if v := got.header.Get("xi-api-key"); v != testKey {
		t.Errorf("xi-api-key = %q, want the configured key", v)
	}
	if v := got.header.Get("Authorization"); v != "" {
		t.Errorf("Authorization = %q, want only the documented xi-api-key header", v)
	}
	if v := got.header.Get("Content-Type"); v != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", v)
	}
	q, _ := url.ParseQuery(got.query)
	if q.Get("output_format") != "wav_24000" {
		t.Errorf("output_format = %q, want wav_24000", q.Get("output_format"))
	}
	var body struct {
		Text    string `json:"text"`
		ModelID string `json:"model_id"`
	}
	if err := json.Unmarshal(got.body, &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body.Text != "Guten Tag." || body.ModelID != "eleven_multilingual_v2" {
		t.Errorf("body = %+v, want the text and the default model id", body)
	}
}

// WHY: the language picks the voice — the practice sentence and the guidance speak with two
// different voices.
func TestElevenLabsSynthesizePicksTheVoiceOfTheLanguage(t *testing.T) {
	var got capture
	srv := fakeProvider(t, &got, http.StatusOK, fakeAudio)
	defer srv.Close()

	if _, err := remote.NewElevenLabs(testConfig(srv.URL)).Synthesize(context.Background(),
		tts.SynthesizeCommand{Text: "Good day.", Language: "en"}); err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if got.path != "/v1/text-to-speech/voice-en" {
		t.Errorf("path = %q, want the English voice", got.path)
	}
}

// WHY: a configured model overrides the default, and a voice id is escaped into the path so an
// id from the environment cannot reshape the URL.
func TestElevenLabsSynthesizeUsesTheConfiguredModelAndEscapesTheVoiceID(t *testing.T) {
	var got capture
	srv := fakeProvider(t, &got, http.StatusOK, fakeAudio)
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.Model = "eleven_flash_v2_5"
	cfg.Voices = map[string]string{"de": "a/b?c"}
	if _, err := remote.NewElevenLabs(cfg).Synthesize(context.Background(),
		tts.SynthesizeCommand{Text: "Hallo", Language: "de"}); err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if got.path != "/v1/text-to-speech/a%2Fb%3Fc" {
		t.Errorf("path = %q, want the voice id escaped", got.path)
	}
	var body struct {
		ModelID string `json:"model_id"`
	}
	_ = json.Unmarshal(got.body, &body)
	if body.ModelID != "eleven_flash_v2_5" {
		t.Errorf("model_id = %q, want the configured model", body.ModelID)
	}
}
