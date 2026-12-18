package session_test

// WHY: the first live run proved a per-turn model cannot lead a conversation — every request
// carried only the current transcript — so the conductor must remember the exchanges it stepped
// and the tutor's speech, and feed that history to the LLM. These tests pin the log rules: a
// stepped transcript becomes a user message, an executed effect batch containing at least one
// speak becomes ONE assistant message with the spoken texts joined by a space, a queued barge-in
// enters the log as the turn it is, and a request carries the prior exchanges — the current
// utterance stays in the transcript, never duplicated. The fakes follow
// scripted_session_test.go's patterns; the vector harness is not used because the assertions
// rest on the recorded requests, which no vector carries.

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the history lives in the requests the LLM port receives, so the fake records whole
// requests — the scripted harness's fake keeps only transcripts.
type recordingLLM struct {
	t        *testing.T
	log      *callLog
	clock    *fakeClock
	source   *fakeSource
	script   []fakeLLMStep
	requests []session.LLMRequest
}

func (l *recordingLLM) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	l.log.add("llm.complete")
	l.requests = append(l.requests, req)
	if len(l.script) == 0 {
		l.t.Errorf("unscripted LLM request for %q", req.Transcript)
		return session.LLMAnswer{}, errors.New("unscripted request")
	}
	step := l.script[0]
	l.script = l.script[1:]
	l.clock.advance(step.advanceMS)
	l.source.queue = append(l.source.queue, step.arrivals...)
	if step.err != nil {
		return session.LLMAnswer{}, step.err
	}
	return step.answer, nil
}

// WHY: the conductor is wired by hand because these tests assert the recorded requests and the
// event stream, not a vector's expectations; the clock and voice fakes keep every measured
// duration deterministic, as the scripted harness does.
func newHistorySession(t *testing.T, inputs []session.Input, llmScript []fakeLLMStep) (*session.Session, *recordingLLM, *recordingListener) {
	t.Helper()
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	for _, in := range inputs {
		src.script = append(src.script, inputStep{advanceMS: 100, input: in})
	}
	llm := &recordingLLM{t: t, log: log, clock: clock, source: src, script: llmScript}
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock, speakMS: 100},
		LLM:      llm,
		Store:    &fakeStore{log: log},
		Clock:    clock,
		Listener: listener,
	})
	return s, llm, listener
}

// WHY: the watchdog only turns a hang into a test failure — Run itself is synchronous and
// deterministic.
func runToCompletion(t *testing.T, s *session.Session) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil: the script ends cleanly", err)
	}
}

func TestConductorFeedsHistoryToTheLLM(t *testing.T) {
	s, llm, _ := newHistorySession(t,
		[]session.Input{
			{Kind: session.InputTurnEnd, Text: "Hallo"},
			{Kind: session.InputTurnEnd, Text: "Mir geht es gut, danke."},
		},
		[]fakeLLMStep{
			{advanceMS: 100, answer: session.LLMAnswer{Verdict: "correct", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Hallo! Wie geht es dir?"}}}},
			{advanceMS: 100, answer: session.LLMAnswer{Verdict: "correct", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Schön zu hören."}}}},
		})
	runToCompletion(t, s)

	if len(llm.requests) != 2 {
		t.Fatalf("LLM requests = %d, want 2: two stepped transcripts", len(llm.requests))
	}
	if got := llm.requests[0].Transcript; got != "Hallo" {
		t.Errorf("first request transcript = %q, want %q", got, "Hallo")
	}
	// WHY: the first request has no prior exchanges — the current utterance stays in the
	// transcript, never duplicated into the history.
	if got := llm.requests[0].History; len(got) != 0 {
		t.Errorf("first request history = %+v, want none: there are no prior exchanges yet", got)
	}
	want := []session.Message{
		{Role: session.RoleUser, Content: "Hallo"},
		{Role: session.RoleAssistant, Content: "Hallo! Wie geht es dir?"},
	}
	if !reflect.DeepEqual(llm.requests[1].History, want) {
		t.Errorf("second request history:\n got  %+v\n want %+v", llm.requests[1].History, want)
	}
	if got := llm.requests[1].Transcript; got != "Mir geht es gut, danke." {
		t.Errorf("second request transcript = %q, want %q: the current utterance stays in the transcript", got, "Mir geht es gut, danke.")
	}
}

// WHY: the correction loop speaks the reply and then the target — the tutor's log entry is ONE
// assistant message with the two texts joined by a space, and the learner's repeat is stepped, so
// it enters the log as a user message. The match that ends the loop stays a machine decision, but
// it no longer ends the conversation in silence: the repeat flows back as a fresh turn, so its
// request carries the pre-append snapshot and the reaction enters the log as an assistant message
// before the next turn's request. The repeat is pinned verbatim (punctuation included): the log
// carries the raw transcript, never the normalized one.
func TestHistoryRecordsCorrectionLoopSpeech(t *testing.T) {
	s, llm, _ := newHistorySession(t,
		[]session.Input{
			{Kind: session.InputTurnEnd, Text: "Ich möchte ein Brot kaufen"},
			{Kind: session.InputTurnEnd, Text: "Ich möchte ein Brot kaufen."},
			{Kind: session.InputTurnEnd, Text: "Ich möchte einen Kaffee bestellen."},
		},
		[]fakeLLMStep{
			{advanceMS: 100, answer: session.LLMAnswer{Verdict: "wrong", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Fast richtig."}}, Translation: session.Translation{Full: session.BilingualText{Target: "Ich möchte ein Brot kaufen."}}}},
			{advanceMS: 100, answer: session.LLMAnswer{Verdict: "correct", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Sehr gut! Genau so."}}}},
			{advanceMS: 100, answer: session.LLMAnswer{Verdict: "correct", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: ""}}}},
		})
	runToCompletion(t, s)

	if len(llm.requests) != 3 {
		t.Fatalf("LLM requests = %d, want 3: the match-triggered request continues the conversation, while the match itself is never decided by the LLM", len(llm.requests))
	}
	if got := llm.requests[1].Transcript; got != "Ich möchte ein Brot kaufen." {
		t.Errorf("match-triggered request transcript = %q, want the repeat verbatim", got)
	}
	// WHY: the snapshot precedes the repeat — the current utterance travels in the transcript,
	// never duplicated into the history.
	wantSnapshot := []session.Message{
		{Role: session.RoleUser, Content: "Ich möchte ein Brot kaufen"},
		{Role: session.RoleAssistant, Content: "Fast richtig. Ich möchte ein Brot kaufen."},
	}
	if !reflect.DeepEqual(llm.requests[1].History, wantSnapshot) {
		t.Errorf("match-triggered request history:\n got  %+v\n want %+v", llm.requests[1].History, wantSnapshot)
	}
	if got := llm.requests[2].Transcript; got != "Ich möchte einen Kaffee bestellen." {
		t.Errorf("next turn transcript = %q, want %q", got, "Ich möchte einen Kaffee bestellen.")
	}
	// WHY: the reaction's assistant message is in the next turn's history — the loop's last
	// exchange is remembered like every other one.
	wantNext := []session.Message{
		{Role: session.RoleUser, Content: "Ich möchte ein Brot kaufen"},
		{Role: session.RoleAssistant, Content: "Fast richtig. Ich möchte ein Brot kaufen."},
		{Role: session.RoleUser, Content: "Ich möchte ein Brot kaufen."},
		{Role: session.RoleAssistant, Content: "Sehr gut! Genau so."},
	}
	if !reflect.DeepEqual(llm.requests[2].History, wantNext) {
		t.Errorf("next turn history:\n got  %+v\n want %+v", llm.requests[2].History, wantNext)
	}
}

// WHY: a barge-in is a real turn, only delayed: it waits in the queue while the answer is
// processed, then is pulled, stepped, and enters the log like every other transcript — the model
// sees the exchange in arrival order. The retired M2 drain dropped it, which would make the log
// lie about what was said; queue-and-process keeps the log honest.
func TestBargeInIsProcessedAndLogged(t *testing.T) {
	s, llm, _ := newHistorySession(t,
		[]session.Input{
			{Kind: session.InputTurnEnd, Text: "Hallo"},
			{Kind: session.InputTurnEnd, Text: "Wie geht es dir?"},
		},
		[]fakeLLMStep{
			{
				advanceMS: 100,
				arrivals:  []session.Input{{Kind: session.InputTurnEnd, Text: "Moment, ich meine ein Brötchen"}},
				answer:    session.LLMAnswer{Verdict: "correct", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Gern, ein Brot."}}},
			},
			{advanceMS: 100, answer: session.LLMAnswer{Verdict: "correct", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Kein Problem."}}}},
			{advanceMS: 100, answer: session.LLMAnswer{Verdict: "correct", Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: ""}}}},
		})
	runToCompletion(t, s)

	if len(llm.requests) != 3 {
		t.Fatalf("LLM requests = %d, want 3: the barge-in is processed as its own turn, between the two scripted inputs", len(llm.requests))
	}
	if got := llm.requests[1].Transcript; got != "Moment, ich meine ein Brötchen" {
		t.Errorf("barge-in request transcript = %q, want the barge-in verbatim", got)
	}
	wantMid := []session.Message{
		{Role: session.RoleUser, Content: "Hallo"},
		{Role: session.RoleAssistant, Content: "Gern, ein Brot."},
	}
	if !reflect.DeepEqual(llm.requests[1].History, wantMid) {
		t.Errorf("barge-in request history:\n got  %+v\n want %+v", llm.requests[1].History, wantMid)
	}
	// WHY: the barge-in's exchange is in the next turn's history — a delayed turn is still a
	// turn, and the model must see it in arrival order.
	if got := llm.requests[2].Transcript; got != "Wie geht es dir?" {
		t.Errorf("third request transcript = %q, want the scripted second input", got)
	}
	wantLast := []session.Message{
		{Role: session.RoleUser, Content: "Hallo"},
		{Role: session.RoleAssistant, Content: "Gern, ein Brot."},
		{Role: session.RoleUser, Content: "Moment, ich meine ein Brötchen"},
		{Role: session.RoleAssistant, Content: "Kein Problem."},
	}
	if !reflect.DeepEqual(llm.requests[2].History, wantLast) {
		t.Errorf("third request history:\n got  %+v\n want %+v", llm.requests[2].History, wantLast)
	}
}
