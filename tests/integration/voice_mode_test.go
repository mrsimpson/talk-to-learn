package integration

// WHY: the voice mode is configuration (VOICE_MODE) and the wiring owns it. An unknown mode
// fails the run visibly before a program starts, and a speaking mode without voices fails the
// same way — the modes speak, so a run with no voices to speak them would stay silent against
// the learner's configured expectation. Silent mode never speaks even with voices configured:
// the tutor's words reach the screen and not the air until the learner asks for them.

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/run"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: same hang-into-failure shape as the timeout, level and voiceless-language pins — without
// the validation the wiring would start the program and block; the short deadline turns that
// hang into a failure naming the missing validation.
func TestRunRejectsAnUnknownVoiceMode(t *testing.T) {
	cfg := runConfig(t, "http://127.0.0.1:1/v1")
	cfg.Voice.VoiceMode = "chatty"

	done := startRun(cfg)
	err := awaitRun(t, done, 2*time.Second)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "voice mode") {
		t.Errorf("run.Run with VoiceMode = %q returned %v, want a prompt error mentioning the voice mode", cfg.Voice.VoiceMode, err)
	}
}

// WHY: the speaking modes voice the conversation — with no TTS voices configured there is
// nothing to voice them with, and the run must say so at startup instead of running silently
// against the configured expectation.
func TestRunRejectsASpeakingModeWithoutVoices(t *testing.T) {
	cfg := runConfig(t, "http://127.0.0.1:1/v1")
	cfg.Voice.VoiceMode = "conversation"

	done := startRun(cfg)
	err := awaitRun(t, done, 2*time.Second)
	if err == nil {
		t.Fatal("run.Run with a speaking voice mode and no voices returned nil, want a prompt error")
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "conversation") || !strings.Contains(msg, "voice") {
		t.Errorf("run.Run returned %v, want an error naming the mode and the voices", err)
	}
}

// WHY: silent mode with voices configured is the invariant the modes rest on — the exchange
// happens (the tutor's words render), but nothing reaches the air: the mode voice drops every
// speak before the gated speaker, so the run exits cleanly without ever invoking the engines.
// The input chain is the headless script (a quiet VAD that never fires, so the only turn is the
// typed one) and the piper override stands in for the engine silent mode never runs.
func TestRunSpeaksNothingInSilentModeWithVoices(t *testing.T) {
	llm := &fakeLLM{}
	srv := httptest.NewServer(llm.handler())
	defer srv.Close()

	wavSrc, err := voice.NewWAVSource(filepath.Join("..", "..", "app", "whisper", "testdata", "brot.wav"))
	if err != nil {
		t.Fatalf("NewWAVSource = %v", err)
	}
	defer wavSrc.Close()

	keysR, keysW := io.Pipe()
	defer keysW.Close()
	frames := &syncBuffer{}

	cfg := runConfig(t, srv.URL)
	cfg.Voice = run.VoiceConfig{
		AudioIn:     &paddedSource{in: wavSrc, pad: 150},
		VAD:         &scriptedVAD{speechWindows: 0},
		STT:         &fixedSTT{},
		TTSVoices:   map[string]string{"en": "en_US-lessac-medium", "de": "de_DE-thorsten-medium"},
		PiperBinary: "/bin/echo",
		// WHY: afplay exists on macOS only; silent mode never runs the player, it only resolves it.
		PlayerBinary: "/bin/echo",
		VoiceMode:    "silent",
	}

	done := startRun(cfg,
		tea.WithInput(keysR),
		tea.WithOutput(frames),
		tea.WithWindowSize(shutdownWidth, shutdownHeight),
		tea.WithoutSignalHandler(),
	)

	typeKeys(keysW, "hi\r")
	awaitText(t, frames, "Sehr gut!")

	typeKeys(keysW, "q\r")

	err = awaitRun(t, done, runReturnLimit)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("run.Run = %v, want nil or the context error: silent mode with voices configured still exits cleanly", err)
	}
}
