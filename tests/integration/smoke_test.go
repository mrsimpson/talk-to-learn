package integration

// WHY: the smoke suite is the cycle's acceptance — it wires the REAL stack headlessly, exactly
// the way the composition root (app/main.go) will: tui.Pump + tui.Shell + tui.Model + a real
// session.Session in a goroutine, with the Listener marshalling session.Event into the UI path
// through program.Send. Nothing is faked that the real program owns. The terminal is replaced by
// an io.Pipe fed the raw key bytes the terminal would send — bubbletea v2's own key parsing turns
// them into the model's messages — and the screen by a mutex-protected buffer the renderer
// writes to; the LLM is an httptest server speaking OpenAI-compatible JSON, the voice a silent
// stub, the store a no-op, the clock real.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/llmtutor"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

const (
	smokeWidth  = 80
	smokeHeight = 24

	// WHY: the structured answer the fake LLM returns — the nested shape the grammar enforces and
	// the adapter resolves: the verdict, the mother-tongue guidance (feedback.en is the side the
	// tutor speaks, hence the "< Sehr gut!" the exchange tests await), and the practice layer
	// carrying the NEXT sentence the learner should say (a correct verdict continues the scenario
	// with one — the live-run fix). The target side of "full" is the sentence to say, rendered as
	// the distinct "→" practice line. The language keys are the configured pair's codes (en/de).
	correctAnswer = `{"verdict":"correct","guidance":{"feedback":{"en":"Sehr gut!","de":"Sehr gut!"},"scenario":{"en":"","de":""}},"translation":{"full":{"en":"I would like a coffee, please.","de":"Ich möchte einen Kaffee, bitte."},"parts":[]}}`
)

// WHY: the compile pins — every stub and the listener must satisfy the port the wiring plugs
// them into, or the tree fails to build the moment a contract drifts.
var (
	_ session.Listener                  = (*programListener)(nil)
	_ session.CommandSink               = (*pumpSink)(nil)
	_ voice.Voice                       = silentVoice{}
	_ session.Store                     = noOpStore{}
	_ session.Clock                     = realClock{}
	_ session.InputSource               = (*tui.Pump)(nil)
	_ func(llmtutor.Config) session.LLM = llmtutor.New
)

// WHY: the headless terminal — the program reads the raw key bytes from one end of the pipe (the
// write blocks until the read loop consumes them, so keys written before the program is up are
// never lost) and renders frames into the buffer at the other.
type stack struct {
	pump     *tui.Pump
	program  *tea.Program
	listener *programListener
	frames   *syncBuffer
	keysW    *io.PipeWriter

	progDone chan error
	ctx      context.Context
	cancel   context.CancelFunc

	// WHY: the conductor's pieces — set by startConductor; the cleanup shutdown only touches
	// fields newStack always sets, so it works with or without a conductor.
	srv     *httptest.Server
	llm     *fakeLLM
	runDone chan error
}

func newStack(t *testing.T) *stack {
	t.Helper()
	keysR, keysW := io.Pipe()
	frames := &syncBuffer{}
	pump := tui.NewPump()
	ctx, cancel := context.WithCancel(context.Background())
	shell := tui.NewShell(ctx, smokeWidth, pump, &pumpSink{pump: pump}, cancel)
	model := tui.NewModel(shell)
	program := tea.NewProgram(model,
		tea.WithInput(keysR),
		tea.WithOutput(frames),
		tea.WithWindowSize(smokeWidth, smokeHeight),
		tea.WithoutSignalHandler(),
	)
	s := &stack{
		pump:     pump,
		program:  program,
		listener: &programListener{program: program},
		frames:   frames,
		keysW:    keysW,
		progDone: make(chan error, 1),
		ctx:      ctx,
		cancel:   cancel,
	}
	t.Cleanup(s.shutdown)
	return s
}

// WHY: the program runs on its own goroutine; Run blocks until the program quits, so the tests
// never touch the model directly — every key and event crosses through the program like the real
// wiring delivers it.
func (s *stack) start(t *testing.T) {
	t.Helper()
	go func() {
		_, err := s.program.Run()
		s.progDone <- err
	}()
}

// WHY: the conductor runs exactly as the composition root will — a real session.Session pulling
// from the pump through the real openai client against the fake server, its events marshalled
// through the listener into the program.
func (s *stack) startConductor(t *testing.T) {
	t.Helper()
	s.llm = &fakeLLM{}
	s.srv = httptest.NewServer(s.llm.handler())
	sess := session.New(session.Deps{
		User:   "learner-1",
		Inputs: s.pump,
		Voice:  silentVoice{},
		LLM: llmtutor.New(llmtutor.Config{
			Provider: "openai", BaseURL: s.srv.URL, Model: "test-model", APIKey: "test-key",
			// WHY: the wire's bilingual fields are keyed by these ISO codes — the schema and the
			// decoder must agree on them, exactly as the composition root supplies them.
			MotherTongue: "English", TargetLanguage: "German",
			MotherTongueCode: "en", TargetLanguageCode: "de",
		}),
		Store:    noOpStore{},
		Clock:    realClock{},
		Listener: s.listener,
	})
	s.runDone = make(chan error, 1)
	go func() { s.runDone <- sess.Run(s.ctx) }()
}

// WHY: the raw bytes the terminal would send — printable runes verbatim, umlauts as UTF-8, Enter
// as "\r", the byte the key decoder maps to KeyEnter.
func (s *stack) typeKeys(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(s.keysW, keys); err != nil {
		t.Fatalf("write keys %q: %v", keys, err)
	}
}

// WHY: events cross goroutines — conductor, Send, Update, render, flush — so the view is polled
// with a deadline instead of slept on; a miss turns a hang into a failure and prints the frames
// rendered so far, which is where a dropped input shows up. The frames are stripped of escape
// sequences first: the view carries cursor control and (on a real terminal) color, and the test
// cares about the visible words, not the styling around them.
func (s *stack) awaitView(t *testing.T, want string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := ansi.Strip(s.frames.String()); strings.Contains(got, want) {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the rendered view never contained %q within 5s; frames so far: %q", want, s.frames.String())
	return ""
}

// WHY: the wiring's shutdown, run from the cleanup so a failing test cannot leave the stack
// running: the run context is cancelled, the pump closes, the program quits and the key pipe
// closes — the read loop cannot be cancelled mid-read on a plain pipe, so only the pipe's end
// frees it. Every step is idempotent and nothing here waits, so the cleanup never hangs; the
// test that pins the shutdown ORDER does it inline and waits.
func (s *stack) shutdown() {
	s.cancel()
	s.pump.Close()
	s.program.Quit()
	_ = s.keysW.Close()
}

// WHY: the production sink — commands reach the conductor through the SAME pump as typed lines,
// the wiring the composition root will use; the smoke test observes commands at the conductor
// boundary instead of at a recording fake.
type pumpSink struct{ pump *tui.Pump }

func (s *pumpSink) Send(ctx context.Context, c session.Command) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.pump.Push(session.Input{Kind: session.InputCommand, Command: c})
	return nil
}

// WHY: the marshalling the shell's single-goroutine WHY demands — Shell.Publish is an unlocked
// append, so the conductor's events cross into the UI goroutine through program.Send, never as
// direct Publish calls. This listener is the piece the composition root mirrors.
type programListener struct{ program *tea.Program }

func (l *programListener) Publish(e session.Event) {
	l.program.Send(tui.EventMsg{Event: e})
}

// WHY: the fake speaks the OpenAI-compatible wire — the real openai client talks to it, so the
// request the adapter builds is exercised for real — and records the transcripts the server
// receives, which is the end-to-end proof that the typed line survived the whole input path.
type fakeLLM struct {
	mu       sync.Mutex
	received []string
}

func (f *fakeLLM) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		for _, m := range req.Messages {
			if m.Role == "user" {
				f.received = append(f.received, m.Content)
			}
		}
		f.mu.Unlock()

		// WHY: the answer content is marshalled as a JSON string so the quotes inside the
		// structured verdict survive the envelope.
		content, err := json.Marshal(correctAnswer)
		if err != nil {
			http.Error(w, "bad answer", http.StatusInternalServerError)
			return
		}
		body := []byte(`{"choices":[{"index":0,"message":{"role":"assistant","content":` +
			string(content) + `,"finish_reason":"stop"}}]}`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}
}

func (f *fakeLLM) transcripts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.received...)
}

// WHY: the smoke test measures the wiring, not speech — the silent voice answers every Speak
// immediately, so the conductor's event flow is never blocked by playback.
type silentVoice struct{}

func (silentVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error { return nil }

// WHY: the M2 conductor never touches the store; the no-op keeps the wiring honest without
// pretending persistence exists.
type noOpStore struct{}

func (noOpStore) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	return learner.NewProfile(), nil
}

func (noOpStore) LoadExpressions(ctx context.Context, user string) ([]learner.Expression, error) {
	return nil, nil
}

func (noOpStore) SaveExpressions(ctx context.Context, user string, expressions []learner.Expression) error {
	return nil
}

func (noOpStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	return nil
}

// WHY: the smoke test asserts no durations, so the real clock is the simplest honest choice.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// WHY: the renderer's goroutine writes frames and the test goroutine reads them; the buffer is
// the only state shared between the two, so it carries its own lock.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (w *syncBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *syncBuffer) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// WHY: (a) — typing "hi" + Enter makes the conductor deliver the turn-end through the pump. The
// rendered "> hi" alone cannot prove it, because the input line renders the same; the assertion
// is the conductor's own state event: "[awaiting-llm]" can only be published after the conductor
// pulled InputTurnEnd{"hi"} and stepped the machine, and the transcript event is rendered before
// it. With Enter unrouted the wait times out — the typed line never leaves the input line.
func TestEnterDeliversTheTurnEndToTheConductor(t *testing.T) {
	s := newStack(t)
	s.start(t)
	s.startConductor(t)

	s.typeKeys(t, "hi\r")

	view := s.awaitView(t, "awaiting-llm")
	if !strings.Contains(view, "hi") {
		t.Errorf("the view = %q, want the conductor's transcript event rendered", view)
	}
}

// WHY: (b) — an event that reaches the listener appears in the rendered view: the listener sends
// the EventMsg into the program, Update publishes it into the shell, and the view renders it.
// The real program is drivable headlessly, so this pins the Listener→EventMsg→Update→View
// marshalling with the real program instead of by calling the Model directly; the end-to-end
// test below walks the same path with real conductor events.
func TestListenerEventsAppearInTheRenderedView(t *testing.T) {
	s := newStack(t)
	s.start(t)

	s.listener.Publish(session.Event{Kind: session.KindTranscript, Text: "hallo"})
	s.listener.Publish(session.Event{Kind: session.KindTutorText, Text: "Sehr gut!"})

	view := s.awaitView(t, "hallo")
	if !strings.Contains(view, "Sehr gut!") {
		t.Errorf("the view = %q, want both events rendered", view)
	}
}

// WHY: (c) — q on an empty line cancels the run: Run returns the ctx error, the pump closes only
// AFTER Run returned (closing earlier would drop the queue of a still-running conductor), and
// the wiring shuts down cleanly — the program exits without an error and no goroutine survives.
func TestQuitCancelsTheRunAndShutsDownCleanly(t *testing.T) {
	baseline := runtime.NumGoroutine()
	s := newStack(t)
	s.start(t)
	s.startConductor(t)

	s.typeKeys(t, "q")

	select {
	case err := <-s.runDone:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %v, want the context error: q cancels the run", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after q: the quit key did not cancel the run")
	}

	// WHY: the shutdown order the composition root mirrors — the pump closes after the conductor
	// is gone, and the close is observable: the stream is at its end.
	s.pump.Close()
	if _, err := s.pump.Next(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("Next after the shutdown Close = %v, want io.EOF", err)
	}

	s.program.Quit()
	select {
	case err := <-s.progDone:
		if err != nil {
			t.Errorf("program.Run = %v, want nil: the quit path shuts the program down cleanly", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the program did not exit after Quit")
	}
	_ = s.keysW.Close()
	s.srv.Close()

	// WHY: no HTTP request was made on this path, so no idle connection can keep transport
	// goroutines alive — every goroutine of the stack must be gone by the deadline.
	awaitNoGoroutineGrowth(t, baseline)
}

// WHY: (d) — "r" on an empty line reaches the command sink, and the smoke wiring's sink is the
// production one: the command travels through the pump into the conductor, which answers with its
// state event. The observed boundary is the conductor's, so the pin covers key → model → shell →
// sink → pump → conductor → event → view.
func TestRepeatKeyReachesTheConductorThroughTheSink(t *testing.T) {
	s := newStack(t)
	s.start(t)
	s.startConductor(t)

	s.typeKeys(t, "r")

	s.awaitView(t, "listening")
}

// WHY: the end-to-end exchange — the typed line, umlauts and spaces included, travels the whole
// stack: keys → model → shell → pump → conductor → openai client → the fake server, whose
// structured verdict answers back through the conductor, the listener and the program until the
// tutor text is on the rendered screen and the server has recorded the transcript.
func TestTypedExchangeReachesTheLLMAndTheTutorAnswers(t *testing.T) {
	s := newStack(t)
	s.start(t)
	s.startConductor(t)

	const line = "Ich möchte ein Brot kaufen"
	s.typeKeys(t, line+"\r")

	// WHY: the correct verdict continues the scenario with the next sentence — rendered as the
	// distinct practice line after the mother-tongue feedback. Waiting for the practice line
	// (rendered last) pins the whole exchange: the transcript, the feedback, the sentence to say
	// next. This is the live-run fix end to end: the learner is told what to say.
	view := s.awaitView(t, "Ich möchte einen Kaffee, bitte.")
	if !strings.Contains(view, "Sehr gut!") {
		t.Errorf("the view = %q, want the feedback line %q rendered", view, "Sehr gut!")
	}
	if !strings.Contains(view, line) {
		t.Errorf("the view = %q, want the transcript event %q rendered", view, line)
	}
	if tr := s.llm.transcripts(); len(tr) != 1 || tr[0] != line {
		t.Errorf("the LLM server received %q, want exactly the transcript %q", tr, line)
	}
}

// WHY: the shutdown must not leak: the conductor's goroutine, the program's goroutines and the
// server must all be gone. The count is polled with a small tolerance because the program stops
// its goroutines asynchronously after Run returns; a real leak never comes back down.
func awaitNoGoroutineGrowth(t *testing.T, baseline int) {
	t.Helper()
	const tolerance = 4
	deadline := time.Now().Add(5 * time.Second)
	for n := runtime.NumGoroutine(); n > baseline+tolerance; n = runtime.NumGoroutine() {
		if time.Now().After(deadline) {
			t.Errorf("goroutines leaked: %d at the end against a baseline of %d (tolerance +%d)", n, baseline, tolerance)
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}
