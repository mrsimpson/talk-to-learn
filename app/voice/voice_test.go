package voice_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/models/catalog"
	"github.com/mrsimpson/talk-to-learn/app/session/speech"
	"github.com/mrsimpson/talk-to-learn/app/voice"
	"github.com/mrsimpson/talk-to-learn/app/voice/stt"
)

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }

// WHY: the zero config is the keyboard-only session: the texts reach the screen, and nothing on
// the machine is looked for.
func TestAVoiceWithoutEnginesIsSilent(t *testing.T) {
	v, err := voice.New(context.Background(), voice.Config{Clock: wallClock{}})
	if err != nil {
		t.Fatalf("New = %v, want nil", err)
	}
	if v.CanListen() || v.CanSpeak() || v.OnDemand() != nil {
		t.Error("a voice without engines claims to listen or to speak")
	}
	if err := v.Speak(context.Background(), speech.SpeakCommand{Text: "Hallo"}); err != nil {
		t.Errorf("Speak = %v, want nil", err)
	}
	v.Listen(context.Background(), nil, nil)
	if err := v.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}

func TestValidateRefusesASpeakingModeWithoutVoices(t *testing.T) {
	if err := (voice.Config{Mode: "conversation"}).Validate(); !errors.Is(err, voice.ErrNoVoices) {
		t.Errorf("Validate = %v, want ErrNoVoices", err)
	}
	if err := (voice.Config{Mode: "chatty"}).Validate(); err == nil {
		t.Error("Validate accepts an unknown mode")
	}
	if err := (voice.Config{}).Validate(); err != nil {
		t.Errorf("Validate of the zero config = %v, want nil", err)
	}
}

type fakeEar struct{}

func (fakeEar) Read(context.Context) ([]float32, error) { return nil, io.EOF }
func (fakeEar) Process([]float32) (float32, error)      { return 0, nil }
func (fakeEar) Reset()                                  {}
func (fakeEar) Transcribe(context.Context, []float32) (stt.Transcript, error) {
	return stt.Transcript{}, nil
}

// WHY: the player writes a file, so the test sees whether a sound was made. Silent mode keeps the
// conversation off the air and still voices a sentence the learner asked for.
func TestTheModeRulesTheConversationAndNotTheRequest(t *testing.T) {
	dir := t.TempDir()
	script := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	played := filepath.Join(dir, "played")
	v, err := voice.New(context.Background(), voice.Config{
		AudioIn: fakeEar{}, VAD: fakeEar{}, STT: fakeEar{},
		TargetLanguageCode: "de",
		Models:             &recordingCatalog{},
		TTSVoices:          map[string]string{"de": "some-voice"},
		PiperBinary:        script("piper", "cat >/dev/null; echo audio"),
		PlayerBinary:       script("player", "echo x >> "+played),
		Clock:              wallClock{},
	})
	if err != nil {
		t.Fatalf("New = %v", err)
	}
	cmd := speech.SpeakCommand{Text: "Guten Tag.", Language: "de", Content: speech.ContentPartner}
	sounds := func() int {
		raw, _ := os.ReadFile(played)
		return strings.Count(string(raw), "x")
	}
	speak := func(s speech.Speaker) {
		t.Helper()
		if err := s.Speak(context.Background(), cmd); err != nil {
			t.Fatalf("Speak = %v", err)
		}
	}
	speak(v)
	if n := sounds(); n != 0 {
		t.Errorf("%d sounds in silent mode, want none", n)
	}
	speak(v.OnDemand())
	if n := sounds(); n != 1 {
		t.Errorf("%d sounds after the request, want 1", n)
	}
	if mode := v.CycleMode(); mode != "conversation" || v.Mode() != mode {
		t.Errorf("mode = %q, want conversation", mode)
	}
	speak(v)
	if n := sounds(); n != 2 {
		t.Errorf("%d sounds after the mode changed, want 2", n)
	}
}

type recordingCatalog struct {
	ensured []string
	missing string
}

func (c *recordingCatalog) Get(string) (catalog.Model, bool) { return catalog.Model{}, false }
func (c *recordingCatalog) List() []catalog.Model            { return nil }
func (c *recordingCatalog) Ensure(_ context.Context, name string) (string, error) {
	c.ensured = append(c.ensured, name)
	if name == c.missing {
		return "", errors.New("download failed")
	}
	return name, nil
}

func speakingConfig(models catalog.Catalog, provider string) voice.Config {
	return voice.Config{
		AudioIn: fakeEar{}, VAD: fakeEar{}, STT: fakeEar{},
		MotherTongueCode: "en", TargetLanguageCode: "de",
		Models:      models,
		TTSProvider: provider,
		TTSVoices:   map[string]string{"en": "english", "de": "german", "es": "spanish"},
		PiperBinary: "sh", PlayerBinary: "sh",
		Clock: wallClock{},
	}
}

func TestTheVoicesOfThePairAreFetchedAtTheStart(t *testing.T) {
	models := &recordingCatalog{}
	if _, err := voice.New(context.Background(), speakingConfig(models, "local")); err != nil {
		t.Fatalf("New = %v", err)
	}
	want := []string{"english", "english.json", "german", "german.json"}
	if !slices.Equal(models.ensured, want) {
		t.Errorf("fetched %q, want %q: each voice with its config, and none outside the pair", models.ensured, want)
	}
}

func TestARemoteVoiceFetchesNoModel(t *testing.T) {
	models := &recordingCatalog{}
	if _, err := voice.New(context.Background(), speakingConfig(models, "elevenlabs")); err != nil {
		t.Fatalf("New = %v", err)
	}
	if len(models.ensured) != 0 {
		t.Errorf("fetched %q, want nothing", models.ensured)
	}
}

func TestAMissingVoiceStopsTheStart(t *testing.T) {
	for _, missing := range []string{"german", "german.json"} {
		if _, err := voice.New(context.Background(), speakingConfig(&recordingCatalog{missing: missing}, "local")); err == nil || !strings.Contains(err.Error(), "download failed") {
			t.Errorf("New without %s = %v, want the failed download before the user interface starts", missing, err)
		}
	}
}
