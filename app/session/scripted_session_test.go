package session_test

// The headless scripted session: the acceptance test of milestone M2. A session runs end to end
// against fake voice, LLM and store, an injected clock and a recording listener.
//
// External test package on purpose: the tests use only the public API of the block, which is the
// discipline we want for the contracts (if-ui, if-llm, if-store, if-voice).
//
// The contract this file expects (written by the green phase into ui.go, llm.go, store.go and
// voice.go):
//
//	voice.Voice        Next(ctx) (voice.Event, error)      blocks until the next event; io.EOF ends the script
//	                   Pending() []voice.Event             events that arrived meanwhile, without blocking
//	                   Speak(ctx, voice.SpeakCommand) error  blocks until the text is spoken
//	voice.Event        {Kind voice.EventKind, Text string}  voice.EventTurnEnd: a confirmed end of turn
//	session.LLM        Complete(ctx, session.LLMRequest) (session.LLMAnswer, error)
//	session.Store      LoadProfile(ctx, user) / SaveEvidence(ctx, user, evidence)
//	session.Clock      Now() time.Time
//	session.Listener   Publish(session.Event)   (the if-ui port: an interface with plain data)
//	session.New(session.Deps{...}) *session.Session; (*Session).Run(ctx) error; (*Session).State()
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

type scriptedVoiceEvent struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type scriptedVector struct {
	Description string `json:"description"`
	User        string `json:"user"`
	Script      struct {
		Voice []struct {
			AdvanceMS int64              `json:"advance_ms"`
			Event     scriptedVoiceEvent `json:"event"`
		} `json:"voice"`
		SpeakMS int64 `json:"speak_ms"`
		LLM     []struct {
			AdvanceMS         int64                `json:"advance_ms"`
			Error             string               `json:"error"`
			ArrivesDuringCall []scriptedVoiceEvent `json:"arrives_during_call"`
			Answer            *struct {
				Verdict string `json:"verdict"`
				Target  string `json:"target"`
				Reply   string `json:"reply"`
			} `json:"answer"`
		} `json:"llm"`
	} `json:"script"`
	Expected struct {
		Events      []wireEvent `json:"events"`
		PortCalls   []string    `json:"port_calls"`
		Spoken      []string    `json:"spoken"`
		LLMRequests []string    `json:"llm_requests"`
		StoreCalls  int         `json:"store_calls"`
	} `json:"expected"`
}

func loadVector(t *testing.T, name string) scriptedVector {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v scriptedVector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
	if len(v.Expected.Events) == 0 {
		t.Fatal("test vector expects no events")
	}
	return v
}

func toVoiceEvent(t *testing.T, e scriptedVoiceEvent) voice.Event {
	t.Helper()
	if e.Kind != "turn-end" {
		t.Fatalf("test vector: unknown voice event kind %q", e.Kind)
	}
	return voice.Event{Kind: voice.EventTurnEnd, Text: e.Text}
}

// --- fakes (local to the test; they record calls in order) ---------------------------------------

// callLog is the ordered record of calls through the ports. Pending is a non-blocking poll and
// is deliberately not recorded: how often the conductor polls is not part of the specification.
type callLog struct{ calls []string }

func (l *callLog) add(call string) { l.calls = append(l.calls, call) }

// fakeClock is the injected clock; only the fakes advance it, so every duration is deterministic.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time   { return c.now }
func (c *fakeClock) advance(ms int64) { c.now = c.now.Add(time.Duration(ms) * time.Millisecond) }
func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
}

type fakeVoice struct {
	t       *testing.T
	log     *callLog
	clock   *fakeClock
	script  []voiceStep
	speakMS int64
	pending []voice.Event
	spoken  []string
}

type voiceStep struct {
	advanceMS int64
	event     voice.Event
}

func (v *fakeVoice) Next(ctx context.Context) (voice.Event, error) {
	v.log.add("voice.next")
	if err := ctx.Err(); err != nil {
		return voice.Event{}, err
	}
	if len(v.script) == 0 {
		return voice.Event{}, io.EOF
	}
	step := v.script[0]
	v.script = v.script[1:]
	v.clock.advance(step.advanceMS)
	return step.event, nil
}

func (v *fakeVoice) Pending() []voice.Event {
	events := v.pending
	v.pending = nil
	return events
}

func (v *fakeVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error {
	v.log.add("voice.speak")
	// The conductor only ever holds machine-produced state and must never speak empty text. There
	// is no filter in the conductor: a filter would hide a machine regression, this fake reports it.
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
	arrivals  []voice.Event
	answer    session.LLMAnswer
}

type fakeLLM struct {
	t        *testing.T
	log      *callLog
	clock    *fakeClock
	voice    *fakeVoice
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
	// The learner speaks while the request is in flight: the events wait in the voice.
	l.voice.pending = append(l.voice.pending, step.arrivals...)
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
// deterministic; the watchdog goroutine only turns a hang into a test failure.
func runScripted(t *testing.T, v scriptedVector) outcome {
	t.Helper()
	log := &callLog{}
	clock := newFakeClock()

	fv := &fakeVoice{t: t, log: log, clock: clock, speakMS: v.Script.SpeakMS}
	for _, s := range v.Script.Voice {
		fv.script = append(fv.script, voiceStep{advanceMS: s.AdvanceMS, event: toVoiceEvent(t, s.Event)})
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, voice: fv}
	for _, s := range v.Script.LLM {
		step := fakeLLMStep{advanceMS: s.AdvanceMS}
		for _, a := range s.ArrivesDuringCall {
			step.arrivals = append(step.arrivals, toVoiceEvent(t, a))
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
		Voice:    fv,
		LLM:      fl,
		Store:    &fakeStore{log: log},
		Clock:    clock,
		Listener: listener,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	var runErr error
	select {
	case runErr = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not terminate: the session hangs")
	}

	return outcome{
		events: encodeEvents(t, listener.events),
		log:    log,
		voice:  fv,
		llm:    fl,
		state:  s.State(),
		runErr: runErr,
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

// assertOutcome checks what all three scenarios share: a clean run, the machine back in
// listening, and exactly the expected events and port calls, in order.
func assertOutcome(t *testing.T, v scriptedVector, got outcome) {
	t.Helper()
	if got.runErr != nil {
		t.Errorf("Run = %v, want nil: the script ends cleanly", got.runErr)
	}
	if !reflect.DeepEqual(got.state, conversation.New()) {
		t.Errorf("final state = %+v, want %+v: the request cycle is over", got.state, conversation.New())
	}
	if !reflect.DeepEqual(got.events, v.Expected.Events) {
		t.Errorf("events:\n got  %+v\n want %+v", got.events, v.Expected.Events)
	}
	if !reflect.DeepEqual(got.log.calls, v.Expected.PortCalls) {
		t.Errorf("port calls:\n got  %v\n want %v", got.log.calls, v.Expected.PortCalls)
	}
	if !reflect.DeepEqual(got.voice.spoken, v.Expected.Spoken) {
		t.Errorf("spoken (verbatim, in order):\n got  %q\n want %q", got.voice.spoken, v.Expected.Spoken)
	}
	if !reflect.DeepEqual(got.llm.requests, v.Expected.LLMRequests) {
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

// --- scenarios -------------------------------------------------------------------------------

// Scenario 1: one full turn. The transcript, the reply that will be spoken and the timing of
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

// Scenario 2: barge-in. A transcript arrives while the machine awaits the LLM. The conductor
// drops it and says so in the stream; the first turn proceeds with its own answer.
//
// The conversation ignores a transcript in awaiting-llm anyway, so "the machine never receives
// it" is not observable through the machine: the assertions rest on the dropped event, the single
// LLM request and the unchanged flow of the first turn.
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

// Scenario 3: an LLM failure does not hang. The conductor feeds the machine a malformed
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
