package session_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestAPracticeSentenceCarriesItsParts(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	src.script = []inputStep{
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Guten Tag"}},
		{input: session.Input{Kind: session.InputCommand, Command: session.CommandSpeakLast}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{{answer: session.LLMAnswer{
		Verdict:  "correct",
		Guidance: session.Guidance{Scenario: session.BilingualText{MotherTongue: "You are in a café."}},
		Translation: session.Translation{
			Full: session.BilingualText{Target: "Mit Milch oder Zitrone?"},
			Parts: []session.BilingualText{
				{Target: "mit Milch", MotherTongue: "with milk"},
				{Target: "oder", MotherTongue: ""},
				{Target: "Zitrone", MotherTongue: "lemon"},
			},
		},
	}}}
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		Speaker:  &fakeVoice{t: t, log: log, clock: clock},
		LLM:      fl,
		Store:    &recordingStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: listener,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	last := listener.events[len(listener.events)-1]
	for _, e := range listener.events {
		if e.Kind == session.KindExpressions {
			last = e
		}
	}
	met := []session.Part{{Text: "Zitrone", Meaning: "lemon", Met: 1}, {Text: "mit Milch", Meaning: "with milk", Met: 1}}
	if last.Kind != session.KindExpressions || !reflect.DeepEqual(last.Expressions, met) {
		t.Errorf("last list = %+v, want %v", last, met)
	}

	want := []session.Part{{Text: "mit Milch", Meaning: "with milk"}, {Text: "Zitrone", Meaning: "lemon"}}
	practice := 0
	for _, e := range listener.events {
		if e.Kind != session.KindTutorText {
			continue
		}
		if !e.Practice {
			if e.Parts != nil {
				t.Errorf("guidance %q carries parts %v, want none", e.Text, e.Parts)
			}
			continue
		}
		practice++
		if !reflect.DeepEqual(e.Parts, want) {
			t.Errorf("parts = %v, want %v: complete ones only", e.Parts, want)
		}
	}
	if practice != 2 {
		t.Errorf("practice events = %d, want 2: the answer and the voiced repeat", practice)
	}
}

type expressionStore struct {
	*recordingStore
	stored []learner.Expression
}

func (s *expressionStore) LoadExpressions(context.Context, string) ([]learner.Expression, error) {
	return s.stored, nil
}

func (s *expressionStore) SaveExpressions(_ context.Context, _ string, e []learner.Expression) error {
	s.stored = append(s.stored, e...)
	return nil
}

func TestTheListHoldsEarlierRunsAndCountsARepeatedLineOnce(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	src.script = []inputStep{
		{input: session.Input{Kind: session.InputCommand, Command: session.CommandListExpressions}},
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Guten Tag"}},
		{input: session.Input{Kind: session.InputTurnEnd, Text: "What does that mean?"}},
	}
	line := fakeLLMStep{answer: session.LLMAnswer{
		Verdict: "correct",
		Translation: session.Translation{
			Full:  session.BilingualText{Target: "Mit Milch?"},
			Parts: []session.BilingualText{{Target: "Mit Milch?", MotherTongue: "with milk"}},
		},
	}}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{line, line}
	store := &expressionStore{
		recordingStore: &recordingStore{log: log, profile: learner.NewProfile()},
		stored:         []learner.Expression{{Text: "mit Milch", Meaning: "with milk"}},
	}
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User: "learner-1", Inputs: src, Voice: &fakeVoice{t: t, log: log, clock: clock},
		LLM: fl, Store: store, Clock: clock, Listener: listener,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	var got [][]session.Part
	for _, e := range listener.events {
		if e.Kind == session.KindExpressions {
			got = append(got, e.Expressions)
		}
	}
	want := [][]session.Part{
		{{Text: "mit Milch", Meaning: "with milk", Met: 1}},
		{{Text: "Mit Milch", Meaning: "with milk", Met: 2}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lists = %v, want %v", got, want)
	}
	if len(store.stored) != 2 {
		t.Errorf("stored = %v, want one new meeting", store.stored)
	}
}

func TestThePartnersLineAndTheLearnersSentenceStayApart(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	src.script = []inputStep{
		{input: session.Input{Kind: session.InputTurnEnd, Text: "I want to see a doctor"}},
		{input: session.Input{Kind: session.InputCommand, Command: session.CommandListenAgain}},
		{input: session.Input{Kind: session.InputCommand, Command: session.CommandSpeakLast}},
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Ja, um zehn."}},
	}
	llm := &recordingLLM{t: t, log: log, clock: clock, source: src}
	llm.script = []fakeLLMStep{{answer: session.LLMAnswer{
		Verdict: "correct",
		Partner: session.BilingualText{Target: "Haben Sie einen Termin?", MotherTongue: "Do you have an appointment?"},
		Translation: session.Translation{
			Full:  session.BilingualText{Target: "Ja, um zehn Uhr.", MotherTongue: "Yes, at ten."},
			Parts: []session.BilingualText{{Target: "um zehn Uhr", MotherTongue: "at ten"}},
		},
	}}, {answer: session.LLMAnswer{Verdict: "correct"}}}
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User: "learner-1", Inputs: src,
		Voice: &fakeVoice{t: t, log: log, clock: clock}, Speaker: &fakeVoice{t: t, log: log, clock: clock},
		LLM: llm, Store: &recordingStore{log: log, profile: learner.NewProfile()}, Clock: clock, Listener: listener,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	partner := session.Event{Kind: session.KindTutorText, Text: "Haben Sie einen Termin?", Partner: true, Translation: "Do you have an appointment?"}
	own := session.Event{Kind: session.KindTutorText, Text: "Ja, um zehn Uhr.", Practice: true, Translation: "Yes, at ten.", Parts: []session.Part{{Text: "um zehn Uhr", Meaning: "at ten"}}}
	var got []session.Event
	for _, e := range listener.events {
		if e.Kind == session.KindTutorText {
			got = append(got, e)
		}
	}
	// WHY: the turn, then listen-again (the partner), then speak-last (the learner's sentence).
	if want := []session.Event{partner, own, partner, own}; !reflect.DeepEqual(got, want) {
		t.Errorf("tutor texts:\n got  %+v\n want %+v", got, want)
	}
	history := llm.requests[1].History
	if want := "Haben Sie einen Termin? [suggested to the learner: Ja, um zehn Uhr.]"; len(history) != 2 || history[1].Content != want {
		t.Errorf("history = %+v, want the suggestion marked: %q", history, want)
	}
}
