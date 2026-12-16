package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the real version is injected at build time; "dev" is only the fallback.
var version = "dev"

// WHY: the first frames render before the terminal reports its size; WindowSizeMsg resizes the
// shell from then on, so the initial value only shapes the very first paint.
const initialWidth = 80

// WHY: a stalled LLM server would otherwise hang the turn with no end; the deadline is a first
// guess sized for a reasoning model and gets revisited with the S2 latency measurements.
const defaultLLMTimeout = 60 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "talk-to-learn:", err)
		os.Exit(1)
	}
}

func run() error {
	showVersion := flag.Bool("version", false, "print the version and exit")
	llmBase := flag.String("llm-base", "http://127.0.0.1:8000/v1", "base URL of the OpenAI-compatible LLM server")
	llmModel := flag.String("llm-model", "Qwen4-35B-A3B-oQ6e-mtp", "model name the LLM server serves")
	llmTimeout := flag.Duration("llm-timeout", defaultLLMTimeout, "deadline for a single LLM request")
	flag.Parse()

	if *showVersion {
		fmt.Println("talk-to-learn", version)
		return nil
	}

	// WHY: the key comes from the environment only — a flag would leak it into shell history and
	// the process listing, and nothing logs the environment; without it no session can run.
	apiKey := os.Getenv("OMLX_KEY")
	if apiKey == "" {
		return errors.New("no LLM API key: set the OMLX_KEY environment variable")
	}

	ctx, cancel := context.WithCancel(context.Background())
	pump := tui.NewPump()
	shell := tui.NewShell(ctx, initialWidth, pump, pumpSink{pump: pump}, cancel)
	program := tea.NewProgram(tui.NewModel(shell), tea.WithoutSignalHandler())
	listener := &programListener{program: program, done: make(chan struct{})}

	// WHY: the conductor is a real session pulling from the pump; the model never emits
	// tea.Quit, so this watcher owns the program's termination — when the conductor ends (quit
	// key, ctrl+c, or an input error) the program is asked to quit.
	sess := session.New(session.Deps{
		User:   "learner-1",
		Inputs: pump,
		LLM: timeoutLLM{
			inner:   openai.New(openai.Config{BaseURL: *llmBase, Model: *llmModel, APIKey: apiKey}),
			timeout: *llmTimeout,
		},
		Voice:    silentVoice{},
		Store:    noOpStore{},
		Clock:    realClock{},
		Listener: listener,
	})
	runDone := make(chan error, 1)
	go func() { runDone <- sess.Run(ctx) }()
	go func() {
		<-runDone
		program.Quit()
	}()

	// WHY: program.Run blocks on the UI goroutine; the shutdown is ordered so nothing outlives
	// the program: cancel frees a conductor blocked on input or LLM, the conductor is awaited
	// before the pump closes (closing earlier would drop the queue of a still-running
	// conductor), and the events stop crossing into the dead UI through the listener.
	_, progErr := program.Run()
	cancel()
	listener.close()
	runErr := <-runDone
	pump.Close()
	program.Quit() // WHY: defensive no-op on the clean path, where the watcher already quit.

	switch {
	case progErr != nil:
		return progErr
	case runErr != nil && !errors.Is(runErr, context.Canceled):
		return runErr
	}
	return nil
}

// WHY: Config is all-string (pinned by reflection), so the deadline wraps the request context
// instead of the config — the adapter stays transport-only.
type timeoutLLM struct {
	inner   session.LLM
	timeout time.Duration
}

func (t timeoutLLM) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	return t.inner.Complete(ctx, req)
}

// WHY: commands reach the conductor through the SAME pump as typed lines — one queue, one
// puller — so the sink is a thin adapter onto the pump's Push, never a second channel.
type pumpSink struct{ pump *tui.Pump }

func (s pumpSink) Send(ctx context.Context, c session.Command) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.pump.Push(session.Input{Kind: session.InputCommand, Command: c})
	return nil
}

// WHY: Shell.Publish is an unlocked append on the UI goroutine, so the conductor's events cross
// into it through program.Send, never as direct Publish calls. The done guard drops events once
// the program is finished, so a late Publish can never queue work for a dead UI.
type programListener struct {
	program *tea.Program
	done    chan struct{}
	once    sync.Once
}

func (l *programListener) Publish(e session.Event) {
	select {
	case <-l.done:
		return
	default:
	}
	l.program.Send(tui.EventMsg{Event: e})
}

func (l *programListener) close() {
	l.once.Do(func() { close(l.done) })
}

// WHY: voice and audio arrive with M3 (input) and M5 (output); until then Speak accepts and
// discards, so the conductor's event flow is never blocked by playback.
type silentVoice struct{}

func (silentVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error { return nil }

// WHY: persistence arrives with M6; the no-op keeps the wiring honest without pretending.
type noOpStore struct{}

func (noOpStore) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	return learner.NewProfile(), nil
}

func (noOpStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	return nil
}

// WHY: main is the composition root, not the core — the real clock is injected here, so the
// conductor itself stays free of time.Now (design.md).
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }
