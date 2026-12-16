package session_test

// The headless scripted session: the acceptance test of milestone M2. A session runs end to end
// against a fake input source, fake voice, LLM and store, an injected clock and a recording
// listener.
//
// External test package on purpose: the tests use only the public API of the block, which is the
// discipline we want for the contracts (if-ui, if-llm, if-store, if-voice).
//
// The contract this file expects (written by the green phase into input.go, ui.go, llm.go,
// store.go and voice.go):
//
//	session.InputSource  Next(ctx) (session.Input, error)  blocks until the next input; io.EOF ends the script
//	                     DrainTurnEnds() []session.Input   PROVISIONAL: takes the turn-end inputs that arrived
//	                                                       meanwhile out of the queue, without blocking, oldest
//	                                                       first; commands stay queued, in order
//	session.Input        {Kind session.InputKind, Text string, Command session.Command}
//	                     session.InputTurnEnd: a confirmed end of turn (Text is the transcript)
//	                     session.InputCommand: a UI command (Command names it)
//	session.Command      a string; the session's own vocabulary: CommandRepeatTarget, CommandListenAgain
//	voice.Voice          Speak(ctx, voice.SpeakCommand) error  blocks until the text is spoken (output side only)
//	session.LLM          Complete(ctx, session.LLMRequest) (session.LLMAnswer, error)
//	session.Store        LoadProfile(ctx, user) / SaveEvidence(ctx, user, evidence)
//	session.Clock        Now() time.Time
//	session.Listener     Publish(session.Event)   (the if-ui port: an interface with plain data)
//	session.New(session.Deps{User, Inputs, Voice, LLM, Store, Clock, Listener}) *session.Session
//	(*Session).Run(ctx) error; (*Session).State()
//
// Events are asserted through their JSON encoding, not through Go field names: the encoding is
// the language-neutral contract of if-ui. Scripts and expected events are in testdata/*.json.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// --- vector format -------------------------------------------------------------------------

// wireEvent is the language-neutral encoding of a session event. Decoding with unknown fields
// disallowed pins the vocabulary: kind, text, mode, stage, duration_ms, reason.
type wireEvent struct {
	Kind       string `json:"kind"`
	Text       string `json:"text,omitempty"`
	Mode       string `json:"mode,omitempty"`
	Stage      string `json:"stage,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// scriptedInput is the vector encoding of a session.Input: a turn-end (text) or a command.
type scriptedInput struct {
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Command string `json:"command"`
}

type scriptedVector struct {
	Description string `json:"description"`
	User        string `json:"user"`
	Script      struct {
		Inputs []struct {
			AdvanceMS int64         `json:"advance_ms"`
			Input     scriptedInput `json:"input"`
		} `json:"inputs"`
		SpeakMS int64 `json:"speak_ms"`
		LLM     []struct {
			AdvanceMS         int64           `json:"advance_ms"`
			Error             string          `json:"error"`
			ArrivesDuringCall []scriptedInput `json:"arrives_during_call"`
			Answer            *struct {
				Verdict string `json:"verdict"`
				Target  string `json:"target"`
				Reply   string `json:"reply"`
			} `json:"answer"`
		} `json:"llm"`
	} `json:"script"`
	Expected struct {
		Events        []wireEvent `json:"events"`
		PortCalls     []string    `json:"port_calls"`
		Spoken        []string    `json:"spoken"`
		LLMRequests   []string    `json:"llm_requests"`
		StoreCalls    int         `json:"store_calls"`
		FinalMode     string      `json:"final_mode"`
		FinalExpected string      `json:"final_expected"`
	} `json:"expected"`
}

func loadVector(t *testing.T, name string) scriptedVector {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v scriptedVector
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode test vector %s: %v", name, err)
	}
	if len(v.Expected.Events) == 0 {
		t.Fatal("test vector expects no events")
	}
	if v.Expected.FinalMode == "" {
		t.Fatal("test vector pins no final_mode: every scenario states where the machine ends")
	}
	return v
}

func toInput(t *testing.T, e scriptedInput) session.Input {
	t.Helper()
	switch e.Kind {
	case "turn-end":
		return session.Input{Kind: session.InputTurnEnd, Text: e.Text}
	case "command":
		// The command is converted as is: vectors also send names the session does not know.
		return session.Input{Kind: session.InputCommand, Command: session.Command(e.Command)}
	}
	t.Fatalf("test vector: unknown input kind %q", e.Kind)
	return session.Input{}
}

// --- fakes (local to the test; they record calls in order) ---------------------------------------

// callLog is the ordered record of calls through the ports. DrainTurnEnds is a non-blocking poll
// and is deliberately not recorded: how often the conductor polls is not part of the
// specification.
type callLog struct{ calls []string }

func (l *callLog) add(call string) { l.calls = append(l.calls, call) }

// fakeClock is the injected clock; only the fakes advance it, so every duration is deterministic.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time   { return c.now }
func (c *fakeClock) advance(ms int64) { c.now = c.now.Add(time.Duration(ms) * time.Millisecond) }
func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
}

// fakeSource is the merged input source as a deterministic script: Next hands out what arrived
// while the conductor was busy first (queue, no clock advance: it arrived earlier), then the
// script steps, advancing the clock by the step's wait. An exhausted script is io.EOF.
type fakeSource struct {
	log    *callLog
	clock  *fakeClock
	script []inputStep
	queue  []session.Input
}

type inputStep struct {
	advanceMS int64
	input     session.Input
}

func (s *fakeSource) Next(ctx context.Context) (session.Input, error) {
	s.log.add("input.next")
	if err := ctx.Err(); err != nil {
		return session.Input{}, err
	}
	if len(s.queue) > 0 {
		in := s.queue[0]
		s.queue = s.queue[1:]
		return in, nil
	}
	if len(s.script) == 0 {
		return session.Input{}, io.EOF
	}
	step := s.script[0]
	s.script = s.script[1:]
	s.clock.advance(step.advanceMS)
	return step.input, nil
}

// DrainTurnEnds takes the queued turn-ends out of the queue; commands stay, in order. Taking
// them out (not peeking) is the contract: a drained transcript must never come back through Next.
func (s *fakeSource) DrainTurnEnds() []session.Input {
	var drained, kept []session.Input
	for _, in := range s.queue {
		if in.Kind == session.InputTurnEnd {
			drained = append(drained, in)
		} else {
			kept = append(kept, in)
		}
	}
	s.queue = kept
	return drained
}

// fakeVoice is the output side of the voice: it speaks. The fake advances the clock by speakMS.
type fakeVoice struct {
	t       *testing.T
	log     *callLog
	clock   *fakeClock
	speakMS int64
	spoken  []string
}

func (v *fakeVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error {
	v.log.add("voice.speak")
	// The conductor only ever holds machine-produced state (plus the last spoken text, which is
	// machine-produced text) and must never speak empty text. There is no filter in the
	// conductor: a filter would hide a machine regression, this fake reports it.
	if cmd.Text == "" {
		v.t.Errorf("the voice was told to speak empty text")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	v.spoken = append(v.spoken, cmd.Text)
	v.clock.advance(v.speakMS)
	return nil
}

type fakeLLMStep struct {
	advanceMS int64
	err       error
	arrivals  []session.Input
	answer    session.LLMAnswer
}

type fakeLLM struct {
	t        *testing.T
	log      *callLog
	clock    *fakeClock
	source   *fakeSource
	script   []fakeLLMStep
	requests []string
}

func (l *fakeLLM) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	l.log.add("llm.complete")
	l.requests = append(l.requests, req.Transcript)
	if len(l.script) == 0 {
		l.t.Errorf("unscripted LLM request for %q", req.Transcript)
		return session.LLMAnswer{}, errors.New("unscripted request")
	}
	step := l.script[0]
	l.script = l.script[1:]
	l.clock.advance(step.advanceMS)
	// The learner speaks (or presses a key) while the request is in flight: the inputs wait in
	// the source.
	l.source.queue = append(l.source.queue, step.arrivals...)
	if step.err != nil {
		return session.LLMAnswer{}, step.err
	}
	return step.answer, nil
}

// fakeStore records every call; in M2 the conductor must not call it at all (evidence effects
// are deferred debt).
type fakeStore struct{ log *callLog }

func (s *fakeStore) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	s.log.add("store.load-profile")
	return learner.NewProfile(), nil
}

func (s *fakeStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	s.log.add("store.save-evidence")
	return nil
}

// recordingListener is the fake user interface: it keeps the published events in order.
type recordingListener struct{ events []session.Event }

func (r *recordingListener) Publish(e session.Event) { r.events = append(r.events, e) }

// --- the harness -----------------------------------------------------------------------------

type outcome struct {
	events []wireEvent
	log    *callLog
	voice  *fakeVoice
	llm    *fakeLLM
	state  conversation.State
	runErr error
}

// runScripted builds the session from a vector and runs it. Run is synchronous and
// deterministic; the watchdog only turns a hang into a test failure.
func runScripted(t *testing.T, v scriptedVector) outcome {
	t.Helper()
	log := &callLog{}
	clock := newFakeClock()

	src := &fakeSource{log: log, clock: clock}
	for _, s := range v.Script.Inputs {
		src.script = append(src.script, inputStep{advanceMS: s.AdvanceMS, input: toInput(t, s.Input)})
	}
	fv := &fakeVoice{t: t, log: log, clock: clock, speakMS: v.Script.SpeakMS}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	for _, s := range v.Script.LLM {
		step := fakeLLMStep{advanceMS: s.AdvanceMS}
		for _, a := range s.ArrivesDuringCall {
			step.arrivals = append(step.arrivals, toInput(t, a))
		}
		switch {
		case s.Error != "":
			step.err = errors.New(s.Error)
		case s.Answer != nil:
			step.answer = session.LLMAnswer{Verdict: s.Answer.Verdict, Target: s.Answer.Target, Reply: s.Answer.Reply}
		default:
			t.Fatal("test vector: an LLM step needs an error or an answer")
		}
		fl.script = append(fl.script, step)
	}
	listener := &recordingListener{}

	s := session.New(session.Deps{
		User:     v.User,
		Inputs:   src,
		Voice:    fv,
		LLM:      fl,
		Store:    &fakeStore{log: log},
		Clock:    clock,
		Listener: listener,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	runErr := awaitRun(t, startRun(s, ctx))

	return outcome{
		events: encodeEvents(t, listener.events),
		log:    log,
		voice:  fv,
		llm:    fl,
		state:  s.State(),
		runErr: runErr,
	}
}

// startRun runs the session on its own goroutine, so a test can watch it hang instead of hanging
// with it.
func startRun(s *session.Session, ctx context.Context) <-chan error {
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	return done
}

func awaitRun(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not terminate: the session hangs")
		return nil
	}
}

// encodeEvents pushes every event through JSON and decodes it strictly into the documented
// vocabulary: an event field outside the vocabulary fails the test.
func encodeEvents(t *testing.T, events []session.Event) []wireEvent {
	t.Helper()
	wire := make([]wireEvent, 0, len(events))
	for _, e := range events {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatalf("event %+v is not JSON-encodable: %v", e, err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var w wireEvent
		if err := dec.Decode(&w); err != nil {
			t.Fatalf("event %s is outside the if-ui vocabulary: %v", raw, err)
		}
		wire = append(wire, w)
	}
	return wire
}

// sameStrings compares two lists, an absent list equal to an empty one: "nothing was spoken" is
// the same fact whether the fake kept nil or the vector wrote [].
func sameStrings(got, want []string) bool {
	if len(got) == 0 && len(want) == 0 {
		return true
	}
	return reflect.DeepEqual(got, want)
}

// assertOutcome checks what all scenarios share: a clean run, the machine where the vector says
// it ends, and exactly the expected events and port calls, in order.
func assertOutcome(t *testing.T, v scriptedVector, got outcome) {
	t.Helper()
	if got.runErr != nil {
		t.Errorf("Run = %v, want nil: the script ends cleanly", got.runErr)
	}
	if string(got.state.Mode) != v.Expected.FinalMode || got.state.Expected != v.Expected.FinalExpected {
		t.Errorf("final state = %+v, want mode %q with expected %q", got.state, v.Expected.FinalMode, v.Expected.FinalExpected)
	}
	if !reflect.DeepEqual(got.events, v.Expected.Events) {
		t.Errorf("events:\n got  %+v\n want %+v", got.events, v.Expected.Events)
	}
	if !reflect.DeepEqual(got.log.calls, v.Expected.PortCalls) {
		t.Errorf("port calls:\n got  %v\n want %v", got.log.calls, v.Expected.PortCalls)
	}
	if !sameStrings(got.voice.spoken, v.Expected.Spoken) {
		t.Errorf("spoken (verbatim, in order):\n got  %q\n want %q", got.voice.spoken, v.Expected.Spoken)
	}
	if !sameStrings(got.llm.requests, v.Expected.LLMRequests) {
		t.Errorf("LLM requests:\n got  %q\n want %q", got.llm.requests, v.Expected.LLMRequests)
	}
	storeCalls := 0
	for _, c := range got.log.calls {
		if len(c) > 6 && c[:6] == "store." {
			storeCalls++
		}
	}
	if storeCalls != v.Expected.StoreCalls {
		t.Errorf("store calls = %d, want %d: evidence effects are deferred", storeCalls, v.Expected.StoreCalls)
	}
	// Timing: every timing event names its stage and has a non-negative duration; the exact
	// values are in the vector and come from the fake clock.
	for _, e := range got.events {
		if e.Kind == "timing" && (e.Stage == "" || e.DurationMS < 0) {
			t.Errorf("malformed timing event %+v", e)
		}
	}
}

func countKind(events []wireEvent, kind string) int {
	n := 0
	for _, e := range events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

// --- scenarios: the turn (the M2 acceptance scenarios, reworked onto the merged source) -------------

// Scenario G: one full turn. The transcript, the reply that will be spoken and the timing of
// the stages listen, llm and speak reach the stream in order; the reply is spoken verbatim
// (whitespace included, never normalized); the store receives nothing.
func TestScriptedSessionRunsOneTurnEndToEnd(t *testing.T) {
	v := loadVector(t, "scripted_turn_end_to_end.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if len(got.llm.requests) != 1 || got.llm.requests[0] != "Ich möchte ein Brot kaufen" {
		t.Errorf("the LLM received %q, want the transcript", got.llm.requests)
	}
	stages := map[string]bool{}
	for _, e := range got.events {
		if e.Kind == "timing" {
			stages[e.Stage] = true
		}
	}
	for _, stage := range []string{"listen", "llm", "speak"} {
		if !stages[stage] {
			t.Errorf("no timing event for stage %q: no stage without measurement", stage)
		}
	}
}

// Scenario F: barge-in. A transcript arrives while the machine awaits the LLM. The conductor
// takes it out of the source with DrainTurnEnds after the answer is in, drops it and says so in
// the stream; the first turn proceeds with its own answer.
//
// The conversation ignores a transcript in awaiting-llm anyway, so "the machine never receives
// it" is not observable through the machine: the assertions rest on the dropped event, the single
// LLM request, the port calls (the dropped transcript is never pulled through Next) and the
// unchanged flow of the first turn.
func TestScriptedSessionDropsBargeInVisibly(t *testing.T) {
	v := loadVector(t, "scripted_barge_in_dropped.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	dropped := 0
	for _, e := range got.events {
		if e.Kind == "dropped" {
			dropped++
			if e.Text != "Moment, ich meine ein Brötchen" || e.Reason != "barge-in" {
				t.Errorf("dropped event = %+v, want the second transcript with reason barge-in", e)
			}
		}
	}
	if dropped != 1 {
		t.Errorf("dropped events = %d, want 1", dropped)
	}
	if len(got.llm.requests) != 1 {
		t.Errorf("LLM requests = %q: the dropped transcript must not start a request", got.llm.requests)
	}
}

// Scenario F2: only transcripts are barge-in. A command that arrives while the LLM request is in
// flight is NOT dropped and not lost: it stays in the source and the next pull delivers it, so it
// reaches the machine after the answer has been processed. (The drain takes turn-ends only; a
// drain that swallowed commands would lose the learner's key press.)
func TestScriptedSessionKeepsACommandThatArrivedDuringTheRequest(t *testing.T) {
	v := loadVector(t, "scripted_command_during_llm_request.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if n := countKind(got.events, "dropped"); n != 0 {
		t.Errorf("dropped events = %d, want 0: a command is not a barge-in", n)
	}
}

// Scenario H: an LLM failure does not hang. The conductor feeds the machine a malformed
// (empty-verdict) answer; the fallback ends the request cycle; empty reply means no speak
// effect; the failure is visible; the next turn works, so the machine is not stuck.
func TestScriptedSessionSurvivesLLMFailure(t *testing.T) {
	v := loadVector(t, "scripted_llm_failure.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	failures := 0
	for _, e := range got.events {
		if e.Kind == "failure" {
			failures++
			if e.Stage != "llm" || e.Text != "llm unavailable" {
				t.Errorf("failure event = %+v, want stage llm and the error text", e)
			}
		}
	}
	if failures != 1 {
		t.Errorf("failure events = %d, want 1", failures)
	}
	if len(got.voice.spoken) != 1 {
		t.Errorf("spoken = %q: the failed turn must not be spoken", got.voice.spoken)
	}
}

// --- scenarios: commands -----------------------------------------------------------------------

// Scenario A: repeat-target while the machine is in correcting. The session maps its command to
// conversation.CommandRepeatTarget and routes it through Step: the machine steps, so a state event
// is published FIRST (the state is unchanged, the event is idempotent), then the tutor-text of
// the expected sentence, then the speak timing. The target is spoken verbatim. A command is not a
// transcript: it publishes no transcript event and no listen timing, and the LLM is not asked.
func TestScriptedSessionRepeatTargetStepsTheMachineAndSpeaksTheTarget(t *testing.T) {
	v := loadVector(t, "scripted_command_repeat_target.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if n := countKind(got.events, "transcript"); n != 1 {
		t.Errorf("transcript events = %d, want 1: a command is not a transcript", n)
	}
	if len(got.llm.requests) != 1 {
		t.Errorf("LLM requests = %q: a command must not start a request", got.llm.requests)
	}
}

// Scenario A2: repeat-target outside correcting is a machine no-op, and it is still a machine
// step: the state event is published (every step publishes one, no-ops included; the conductor
// never diffs states), and nothing is spoken.
func TestScriptedSessionRepeatTargetOutsideCorrectingPublishesStateAndSpeaksNothing(t *testing.T) {
	v := loadVector(t, "scripted_command_repeat_target_noop.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if len(got.voice.spoken) != 0 {
		t.Errorf("spoken = %q, want nothing: repeat-target has no target to repeat", got.voice.spoken)
	}
}

// Scenario B: listen-again after a spoken reply. The session replays the last spoken text
// verbatim (whitespace included), WITHOUT stepping the machine: between the end of the first
// turn and the replay there is no state event. The replay is published as tutor-text (the text
// the learner is about to hear) and measured like any speak.
func TestScriptedSessionListenAgainReplaysTheLastTextWithoutStepping(t *testing.T) {
	v := loadVector(t, "scripted_command_listen_again.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	// The first turn has exactly two state events (awaiting-llm, listening); the replay adds none.
	if n := countKind(got.events, "state"); n != 2 {
		t.Errorf("state events = %d, want 2: listen-again is a session-level command, it does not step the machine", n)
	}
	lastState := -1
	replay := -1
	for i, e := range got.events {
		switch e.Kind {
		case "state":
			lastState = i
		case "tutor-text":
			replay = i // the last tutor-text is the replay
		}
	}
	if replay < lastState {
		t.Errorf("the replay's tutor-text (event %d) precedes the last state event (%d)", replay, lastState)
	}
	if len(got.voice.spoken) != 2 || got.voice.spoken[0] != got.voice.spoken[1] {
		t.Errorf("spoken = %q, want the same text twice, verbatim", got.voice.spoken)
	}
}

// Scenario B2: "the last spoken text" is the last text that was spoken, not the last reply: after
// a wrong verdict the machine speaks the reply and then the target, so listen-again replays the
// target. The machine stays in correcting with its expected sentence.
func TestScriptedSessionListenAgainReplaysTheTargetAfterACorrection(t *testing.T) {
	v := loadVector(t, "scripted_command_listen_again_after_correction.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if n := countKind(got.events, "state"); n != 2 {
		t.Errorf("state events = %d, want 2 (awaiting-llm, correcting): the replay must not step", n)
	}
}

// Scenario C: listen-again before anything was spoken. Defined behavior: there is nothing to
// replay, so the session publishes a visible dropped event (Text: the command name, Reason:
// session.ReasonNothingSpoken), speaks nothing, does not step the machine and keeps running. Once
// something has been spoken, the same command replays it. The learner was silent for the first
// three seconds: a command reaches the conductor without any transcript before it.
func TestScriptedSessionListenAgainBeforeAnythingSpokenIsDroppedVisibly(t *testing.T) {
	v := loadVector(t, "scripted_command_listen_again_nothing_spoken.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if got.events[0].Kind != "dropped" {
		t.Errorf("first event = %+v, want the dropped event: the command is visible, never silent", got.events[0])
	}
	if n := countKind(got.events, "dropped"); n != 1 {
		t.Errorf("dropped events = %d, want 1", n)
	}
}

// Scenario D: an unknown command (and the empty one). The session rejects it ITSELF with a visible
// dropped event, Reason session.ReasonUnknownCommand, Text the command as sent; it never relies on
// the machine's silent no-op: the machine is not stepped, so no state event is published for it.
// The run continues and the next transcript is handled normally.
func TestScriptedSessionRejectsAnUnknownCommandVisibly(t *testing.T) {
	v := loadVector(t, "scripted_command_unknown.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	dropped := 0
	for _, e := range got.events {
		if e.Kind == "dropped" {
			dropped++
			if e.Reason != "unknown-command" {
				t.Errorf("dropped event = %+v, want reason unknown-command", e)
			}
		}
	}
	if dropped != 2 {
		t.Errorf("dropped events = %d, want 2 (\"rewind\" and the empty command)", dropped)
	}
}

// --- scenarios: waiting for input (a blocking source; the only tests with real goroutines) ------------

// chanSource is a source that really blocks, so a test can observe Run waiting. The channels are
// test machinery: they never appear in a contract. feed delivers inputs; closing it is io.EOF.
// waiting is signalled each time Next starts to wait.
type chanSource struct {
	feed    chan session.Input
	waiting chan struct{}
}

func newChanSource() *chanSource {
	return &chanSource{feed: make(chan session.Input), waiting: make(chan struct{}, 8)}
}

func (c *chanSource) Next(ctx context.Context) (session.Input, error) {
	select {
	case c.waiting <- struct{}{}:
	default:
	}
	select {
	case in, ok := <-c.feed:
		if !ok {
			return session.Input{}, io.EOF
		}
		return in, nil
	case <-ctx.Done():
		return session.Input{}, ctx.Err()
	}
}

func (c *chanSource) DrainTurnEnds() []session.Input { return nil }

func (c *chanSource) awaitWaiting(t *testing.T) {
	t.Helper()
	select {
	case <-c.waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("Run never asked the source for the next input")
	}
}

func newBlockedSession(t *testing.T, src *chanSource) (*session.Session, *recordingListener) {
	t.Helper()
	log := &callLog{}
	clock := newFakeClock()
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		LLM:      &fakeLLM{t: t, log: log, clock: clock, source: &fakeSource{log: log, clock: clock}},
		Store:    &fakeStore{log: log},
		Clock:    clock,
		Listener: listener,
	})
	return s, listener
}

// Scenario E: ctx cancelled while Run waits for the next input. Run returns the ctx error (not
// nil, not a wrapped surprise: errors.Is works), publishes nothing and leaves the machine alone.
func TestRunReturnsTheContextErrorWhenCancelledWhileWaitingForInput(t *testing.T) {
	src := newChanSource()
	s, listener := newBlockedSession(t, src)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startRun(s, ctx)

	src.awaitWaiting(t) // Run is blocked in Next: the learner is silent
	cancel()
	err := awaitRun(t, done)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run = %v, want the context error (context.Canceled)", err)
	}
	if len(listener.events) != 0 {
		t.Errorf("events = %+v, want none: nothing happened", listener.events)
	}
	if !reflect.DeepEqual(s.State(), conversation.New()) {
		t.Errorf("state = %+v, want the fresh state", s.State())
	}
}

// A command reaches the conductor while the learner is SILENT: Run is blocked waiting for input
// and a command alone wakes it. This is why the commands and the transcripts share one source:
// a conductor that only wakes on a voice event would not see the key press until the learner
// speaks. Here no transcript ever arrives.
func TestRunWakesOnACommandWhileTheLearnerIsSilent(t *testing.T) {
	src := newChanSource()
	s, listener := newBlockedSession(t, src)

	done := startRun(s, context.Background())

	src.awaitWaiting(t) // silent: blocked in Next
	select {
	case src.feed <- session.Input{Kind: session.InputCommand, Command: session.CommandRepeatTarget}:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not take the command: a blocked conductor must wake on a command")
	}
	src.awaitWaiting(t) // the command was handled; Run waits again
	close(src.feed)     // the script ends
	if err := awaitRun(t, done); err != nil {
		t.Errorf("Run = %v, want nil", err)
	}

	got := encodeEvents(t, listener.events)
	want := []wireEvent{{Kind: "state", Mode: "listening"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("events:\n got  %+v\n want %+v: the command was a machine step", got, want)
	}
}
