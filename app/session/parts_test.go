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
