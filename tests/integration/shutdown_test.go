package integration

// WHY: these tests pin the contract of the composition-root seam (app/run): Run returns after
// every exit path — quit key, ctrl+c, an exchange followed by quit — and rejects a non-positive
// LLM timeout before it starts anything. The C2 judge's P0: the shutdown had two receivers for
// one conductor result, so the loser of the race blocked forever and the binary never exited.
// package main cannot host such tests (unexported wiring, no seam to drive), so the choreography
// moves to an importable seam, driven headlessly here exactly like the smoke suite: keys through
// an io.Pipe, frames into a buffer, the LLM an httptest fake.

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
	"github.com/charmbracelet/x/ansi"
	"github.com/mrsimpson/talk-to-learn/app/run"
)

const (
	shutdownWidth  = 80
	shutdownHeight = 24

	// WHY: the contract pinned here is "Run returns", not "Run returns fast", so the deadline is
	// generous — but finite, so a deadlock fails the suite with a message instead of hanging the
	// way the shipped binary hangs, which is the defect under test.
	runReturnLimit = 10 * time.Second
)

// WHY: run.Run blocks until the program and the conductor are done, so every test drives it on
// its own goroutine; the result channel is buffered so the goroutine can never block, even if
// the test has already given up.
func startRun(cfg run.Config, progOpts ...tea.ProgramOption) <-chan error {
	done := make(chan error, 1)
	go func() { done <- run.Run(cfg, progOpts...) }()
	return done
}

// WHY: the wait that catches the defect: if the shutdown choreography leaves a receiver blocked,
// Run never returns, and without this deadline the whole suite would hang the same way the
// binary does.
func awaitRun(t *testing.T, done <-chan error, limit time.Duration) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		t.Fatalf("deadlock: run did not return within %s — the shutdown left a receiver blocked", limit)
	}
	return nil
}

// WHY: the pipe write blocks until the program's read loop consumes the bytes, so keys are typed
// from their own goroutine: typing inline would make the test itself deadlock against a program
// that never started, hiding the deadlock the test exists to catch.
func typeKeys(keysW *io.PipeWriter, keys string) {
	go func() {
		// WHY: a closed pipe or a vanished reader is the exit path working, not a failure — the
		// quit key may consume everything before a trailing byte is written.
		_, _ = io.WriteString(keysW, keys)
	}()
}

// WHY: events cross goroutines — conductor, program.Send, Update, render — so the frame buffer is
// polled with a deadline; a miss turns a hang into a failure and prints what rendered so far,
// which is where a dropped event shows up. The frames are stripped of escape sequences first: the
// test cares about the visible words, not the cursor control or color around them.
func awaitText(t *testing.T, frames *syncBuffer, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(ansi.Strip(frames.String()), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the rendered frames never contained %q within 5s; frames so far: %q", want, frames.String())
}

// WHY: the tests care that the wiring returns, not what the LLM answers — the timeout stays
// positive so the wiring starts, because the timeout contract is pinned by its own test below.
// The database points at a per-test temp file, so a run never touches the learner's real store.
func runConfig(t *testing.T, baseURL string) run.Config {
	return run.Config{
		User:         "learner-1",
		BaseURL:      baseURL,
		Model:        "test-model",
		APIKey:       "test-key",
		Timeout:      5 * time.Second,
		InitialWidth: shutdownWidth,
		DBPath:       filepath.Join(t.TempDir(), "test.db"),
	}
}

// WHY: the P0 pin. "q" on an empty line cancels the run, the program exits, and Run must RETURN.
// The choreography under test gives one conductor result two receivers, so one of them blocks
// forever and the process never exits — this test fails by hanging into the deadline message.
func TestRunReturnsAfterQuit(t *testing.T) {
	llm := &fakeLLM{}
	srv := httptest.NewServer(llm.handler())
	defer srv.Close()

	keysR, keysW := io.Pipe()
	defer keysW.Close()
	frames := &syncBuffer{}

	done := startRun(runConfig(t, srv.URL),
		tea.WithInput(keysR),
		tea.WithOutput(frames),
		tea.WithWindowSize(shutdownWidth, shutdownHeight),
		tea.WithoutSignalHandler(),
	)
	typeKeys(keysW, "q\r")

	err := awaitRun(t, done, runReturnLimit)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("run.Run = %v, want nil or the context error: q cancels the run and exits cleanly", err)
	}
	if tr := llm.transcripts(); len(tr) != 0 {
		t.Errorf("the LLM server received %q, want no request: the quit path makes no exchange", tr)
	}
}

// WHY: the same contract through the terminal's interrupt key — ctrl+c cancels the run and Run
// must return. The deadlock hid on the conductor's error path exactly as it does on the quit
// key, so both exit routes are pinned separately.
func TestRunReturnsAfterCtrlC(t *testing.T) {
	llm := &fakeLLM{}
	srv := httptest.NewServer(llm.handler())
	defer srv.Close()

	keysR, keysW := io.Pipe()
	defer keysW.Close()
	frames := &syncBuffer{}

	done := startRun(runConfig(t, srv.URL),
		tea.WithInput(keysR),
		tea.WithOutput(frames),
		tea.WithWindowSize(shutdownWidth, shutdownHeight),
		tea.WithoutSignalHandler(),
	)
	typeKeys(keysW, "\x03")

	err := awaitRun(t, done, runReturnLimit)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("run.Run = %v, want nil or the context error: ctrl+c cancels the run and exits cleanly", err)
	}
	if tr := llm.transcripts(); len(tr) != 0 {
		t.Errorf("the LLM server received %q, want no request: the interrupt path makes no exchange", tr)
	}
}

// WHY: a terminal-error exit is hard to force headlessly, so this pins the ordering contract
// that prevents the mirror bug: a full exchange (keys → conductor → LLM → listener → program →
// view) completes through the seam, then "q" brings Run back, and the fake server saw exactly
// the one request. A shutdown order that broke the event path — a listener closed too early, an
// event crossing into a dead program — would fail the exchange or the return here.
func TestRunReturnsAfterAnExchangeThenQuit(t *testing.T) {
	llm := &fakeLLM{}
	srv := httptest.NewServer(llm.handler())
	defer srv.Close()

	keysR, keysW := io.Pipe()
	defer keysW.Close()
	frames := &syncBuffer{}

	done := startRun(runConfig(t, srv.URL),
		tea.WithInput(keysR),
		tea.WithOutput(frames),
		tea.WithWindowSize(shutdownWidth, shutdownHeight),
		tea.WithoutSignalHandler(),
	)

	typeKeys(keysW, "hi\r")
	awaitText(t, frames, "Sehr gut!")

	typeKeys(keysW, "q\r")

	err := awaitRun(t, done, runReturnLimit)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("run.Run = %v, want nil or the context error: q after the exchange exits cleanly", err)
	}
	if tr := llm.transcripts(); len(tr) != 1 || tr[0] != "hi" {
		t.Errorf("the LLM server received %q, want exactly the one transcript %q", tr, "hi")
	}
}

// WHY: a non-positive timeout wraps every request in an already-expired context, so every LLM
// call fails with no way to succeed; the wiring must reject it up front — before a program, a
// conductor or a request starts.
func TestRunRejectsNonPositiveTimeout(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
	}{
		{"zero", 0},
		{"negative", -1 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := runConfig(t, "http://127.0.0.1:1/v1")
			cfg.Timeout = tc.timeout

			// WHY: a wiring without the validation would start the program and block; the short
			// deadline turns that hang into a failure naming the missing validation.
			done := startRun(cfg)
			err := awaitRun(t, done, 2*time.Second)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "timeout") {
				t.Errorf("run.Run with Timeout = %v returned %v, want a prompt error mentioning the timeout", tc.timeout, err)
			}
		})
	}
}

// WHY: the difficulty knob's level is a CEFR code (F6: A1–C2); an unknown one must fail the run
// visibly — before a program, a conductor or a request starts — rather than ride the seeded
// profile into the prompt as garbage the model has to guess around.
func TestRunRejectsAnUnknownLevel(t *testing.T) {
	cfg := runConfig(t, "http://127.0.0.1:1/v1")
	cfg.Level = "X9"

	// WHY: same hang-into-failure shape as the timeout pin — without the validation the wiring
	// would start the program and block.
	done := startRun(cfg)
	err := awaitRun(t, done, 2*time.Second)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "level") {
		t.Errorf("run.Run with Level = %q returned %v, want a prompt error mentioning the level", cfg.Level, err)
	}
}

// WHY: the speaker must voice both languages of the pair — the guidance in the mother tongue, the
// practice sentence in the target — so a configured voice map missing one of the codes fails the
// run visibly at startup, naming the language and the variable to set, instead of failing at the
// first spoken turn. The pair is configuration (i18n) and the voices follow it. An empty voice map
// is the keyboard-only session, which every other test in this file already runs.
func TestRunRejectsAVoicelessLanguage(t *testing.T) {
	cfg := runConfig(t, "http://127.0.0.1:1/v1")
	cfg.MotherTongue = "German"
	cfg.TargetLanguage = "Spanish"
	cfg.Voice.TTSVoices = map[string]string{"de": "de_DE-thorsten-medium"}

	// WHY: same hang-into-failure shape as the timeout and level pins — without the gate the
	// wiring would start the program and block.
	done := startRun(cfg)
	err := awaitRun(t, done, 2*time.Second)
	if err == nil {
		t.Fatal("run.Run with a target language without a voice returned nil, want a prompt error")
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "spanish") || !strings.Contains(msg, "tts_voice_es") {
		t.Errorf("run.Run returned %v, want an error naming Spanish and TTS_VOICE_ES", err)
	}
}

// WHY: the knob end to end — the configured level and cap ride the seeded profile through the
// capability model onto the difficulty event and into the rendered view, so the user can finally
// see and test a difficulty other than the A1 default. Lowercase on purpose: -level b1 is b1.
func TestRunShowsTheConfiguredDifficulty(t *testing.T) {
	llm := &fakeLLM{}
	srv := httptest.NewServer(llm.handler())
	defer srv.Close()

	keysR, keysW := io.Pipe()
	defer keysW.Close()
	frames := &syncBuffer{}

	cfg := runConfig(t, srv.URL)
	cfg.Level = "b1"
	cfg.MaxSentenceWords = 9

	done := startRun(cfg,
		tea.WithInput(keysR),
		tea.WithOutput(frames),
		tea.WithWindowSize(shutdownWidth, shutdownHeight),
		tea.WithoutSignalHandler(),
	)
	typeKeys(keysW, "hi\r")

	// WHY: the difficulty event rides the first scenario request — the profile loads before the
	// LLM call — so the configured target is on screen before any answer arrives. The header shows
	// it as "[B1 · 9 words · 0 known]".
	awaitText(t, frames, "B1 · 9 words")

	typeKeys(keysW, "q\r")
	if err := awaitRun(t, done, runReturnLimit); err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("run.Run = %v, want nil or the context error: the knob run exits cleanly", err)
	}
}

// WHY: a configured level is practised with the cap the learner had, and once it is removed the
// pair lands on the ladder — two runs on one database, so the wiring and the store carry it.
func TestRunKeepsTheConfiguredPairThenReturnsToTheLadder(t *testing.T) {
	llm := &fakeLLM{}
	srv := httptest.NewServer(llm.handler())
	defer srv.Close()
	cfg := runConfig(t, srv.URL)

	for _, c := range []struct{ level, shown string }{
		{"B1", "B1 · 6 words"},
		{"", "B1 · 10 words"},
	} {
		keysR, keysW := io.Pipe()
		frames := &syncBuffer{}
		cfg.Level = c.level
		done := startRun(cfg,
			tea.WithInput(keysR),
			tea.WithOutput(frames),
			tea.WithWindowSize(shutdownWidth, shutdownHeight),
			tea.WithoutSignalHandler(),
		)
		typeKeys(keysW, "hi\r")
		awaitText(t, frames, c.shown)
		typeKeys(keysW, "q\r")
		if err := awaitRun(t, done, runReturnLimit); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("run.Run = %v, want nil or the context error", err)
		}
		_ = keysW.Close()
	}
}
