package piper_test

// WHY: bb-tts-piper implements if-tts with the piper engine (chapter 5): the piper binary is the
// engine — one sentence per call, text on stdin, WAV on stdout — and the voice models come from
// the model manager, so the engine loads only verified files. The fake piper is a script: the
// adapter is pinned through the same port it will use in production, without the real engine.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/models/catalog"
	"github.com/mrsimpson/talk-to-learn/app/voice/synthesis/piper"
	"github.com/mrsimpson/talk-to-learn/app/voice/tts"
)

// WHY: the catalog fake records what the adapter asked the model manager to ensure — if-models is
// the only way the engine reaches a model file, so the pin proves it.
type fakeCatalog struct {
	ensured []string
}

func (f *fakeCatalog) Get(name string) (catalog.Model, bool) {
	return catalog.Model{Name: name}, true
}

func (f *fakeCatalog) List() []catalog.Model { return nil }

func (f *fakeCatalog) Ensure(ctx context.Context, name string) (string, error) {
	f.ensured = append(f.ensured, name)
	return "/models/" + name, nil
}

// WHY: the fake piper — a shell script standing in for the engine binary. It records its arguments
// and its stdin into the given files, then answers per its behavior: "ok" writes a WAV, "fail"
// exits with a stderr message, "empty" succeeds without audio, "slow" sleeps (the cancellation
// case).
func fakePiper(t *testing.T, dir, behavior string) string {
	t.Helper()
	script := filepath.Join(dir, "piper")
	body := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > \"" + filepath.Join(dir, "args") + "\"\n" +
		"cat > \"" + filepath.Join(dir, "stdin") + "\"\n"
	switch behavior {
	case "ok":
		body += "printf 'RIFF-fake-wav'\n"
	case "fail":
		body += "echo 'model corrupt' >&2\nexit 1\n"
	case "empty":
	case "slow":
		body += "sleep 5\n"
	}
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake piper: %v", err)
	}
	return script
}

func testConfig(t *testing.T, dir, behavior string) piper.Config {
	t.Helper()
	return piper.Config{
		Binary: fakePiper(t, dir, behavior),
		Models: &fakeCatalog{},
		Voices: map[string]piper.Voice{
			"de": {Model: "de_DE-thorsten-medium", Config: "de_DE-thorsten-medium.json"},
		},
	}
}

func TestPiperSynthesizesWithTheConfiguredVoice(t *testing.T) {
	dir := t.TempDir()
	cfg := testConfig(t, dir, "ok")
	client := piper.New(cfg)

	audio, err := client.Synthesize(context.Background(), tts.SynthesizeCommand{
		Text:     "Ich gehe nach Hause.",
		Language: "de",
	})
	if err != nil {
		t.Fatalf("Synthesize = %v, want the audio", err)
	}
	if string(audio) != "RIFF-fake-wav" {
		t.Errorf("audio = %q, want the engine's WAV", audio)
	}
	// WHY: the model manager ensures the voice AND its config — piper discovers the config next
	// to the model, and an unverified file must never reach the engine.
	catalog := cfg.Models.(*fakeCatalog)
	if len(catalog.ensured) != 2 ||
		catalog.ensured[0] != "de_DE-thorsten-medium" ||
		catalog.ensured[1] != "de_DE-thorsten-medium.json" {
		t.Errorf("catalog ensured %q, want the voice and its config", catalog.ensured)
	}
	args, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil {
		t.Fatalf("read fake piper args: %v", err)
	}
	wantArgs := "-m\n/models/de_DE-thorsten-medium\n-f\n-\n"
	if string(args) != wantArgs {
		t.Errorf("piper args = %q, want %q: the engine synthesizes to stdout", args, wantArgs)
	}
	stdin, err := os.ReadFile(filepath.Join(dir, "stdin"))
	if err != nil {
		t.Fatalf("read fake piper stdin: %v", err)
	}
	if string(stdin) != "Ich gehe nach Hause." {
		t.Errorf("piper stdin = %q, want the sentence verbatim", stdin)
	}
}

// WHY: a language without a configured voice fails visibly — the tutor never speaks with a voice
// guessed from the text.
func TestPiperFailsForAnUnknownLanguage(t *testing.T) {
	dir := t.TempDir()
	cfg := testConfig(t, dir, "ok")
	client := piper.New(cfg)

	_, err := client.Synthesize(context.Background(), tts.SynthesizeCommand{
		Text: "Hello.", Language: "fr",
	})
	if err == nil || !strings.Contains(err.Error(), "fr") {
		t.Errorf("Synthesize = %v, want a visible error naming the language", err)
	}
	if catalog := cfg.Models.(*fakeCatalog); len(catalog.ensured) != 0 {
		t.Errorf("catalog ensured %q, want nothing: an unknown language touches no model", catalog.ensured)
	}
}

// WHY: a dead engine fails visibly with its own words — the conductor reports them, the learner
// hears the failure instead of silence.
func TestPiperFailsWithTheEnginesError(t *testing.T) {
	dir := t.TempDir()
	client := piper.New(testConfig(t, dir, "fail"))

	_, err := client.Synthesize(context.Background(), tts.SynthesizeCommand{
		Text: "Hallo.", Language: "de",
	})
	if err == nil || !strings.Contains(err.Error(), "model corrupt") {
		t.Errorf("Synthesize = %v, want the engine's stderr in the error", err)
	}
}

// WHY: a silent success is a failure — the engine exiting without audio would play nothing and
// leave the learner waiting for a voice that never comes.
func TestPiperFailsOnEmptyAudio(t *testing.T) {
	dir := t.TempDir()
	client := piper.New(testConfig(t, dir, "empty"))

	_, err := client.Synthesize(context.Background(), tts.SynthesizeCommand{
		Text: "Hallo.", Language: "de",
	})
	if err == nil {
		t.Error("Synthesize = nil, want an error: the engine produced no audio")
	}
}

// WHY: cancellation kills the engine — a cancelled run must surface the context error quickly,
// never wait for the dying process.
func TestPiperStopsOnCancellation(t *testing.T) {
	dir := t.TempDir()
	client := piper.New(testConfig(t, dir, "slow"))
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := client.Synthesize(ctx, tts.SynthesizeCommand{Text: "Hallo.", Language: "de"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Synthesize = %v, want the context error: cancellation stops the engine", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Synthesize took %s, want the cancellation to stop the engine promptly", elapsed)
	}
}
