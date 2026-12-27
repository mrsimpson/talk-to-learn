package session_test

// WHY: the conductor tags every spoken text with its layer — feedback, scenario, practice —
// because the voice modes act on it: conversation mode speaks the role and the sentence to
// say and keeps the feedback on screen, hands-off speaks everything. This pins the tag
// reaching the voice port on all three speak paths: the turn's batch, the 's' one-shot and
// the 'l' replay — the layer travels beside the language, from the machine's effect.

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
	"github.com/mrsimpson/talk-to-learn/app/session/llm"
)

func TestSessionTagsTheSpokenLayer(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: a wrong verdict with full guidance speaks three texts — the feedback, the scenario
	// and the target as the practice sentence — and the port must see all three layers.
	src.script = []inputStep{
		{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich bin gehen nach Hause"}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{
		{answer: llm.Answer{
			Verdict: "wrong",
			Guidance: llm.Guidance{
				Feedback: llm.BilingualText{MotherTongue: "Fast richtig."},
				Scenario: llm.BilingualText{MotherTongue: "Du bist in der Bäckerei."},
			},
			Translation: llm.Translation{
				Full: llm.BilingualText{Target: "Ich gehe nach Hause."},
			},
		}},
	}
	voice := &fakeVoice{t: t, log: log, clock: clock}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    voice,
		LLM:      fl,
		Store:    &recordingStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: &recordingListener{},
		Languages: session.Languages{
			MotherTongueCode:   "en",
			TargetLanguageCode: "de",
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	wantContents := []string{"feedback", "scenario", "practice"}
	if !reflect.DeepEqual(voice.contents, wantContents) {
		t.Errorf("spoken contents = %q, want %q: the feedback, then the role, then the sentence to say", voice.contents, wantContents)
	}
	wantLanguages := []string{"en", "en", "de"}
	if !reflect.DeepEqual(voice.languages, wantLanguages) {
		t.Errorf("spoken languages = %q, want %q", voice.languages, wantLanguages)
	}
}

func TestSpeakLastCarriesThePracticeLayer(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: the 's' one-shot voices the last practice sentence — the port must see it tagged
	// practice, the layer the modes speak even in conversation mode.
	src.script = []inputStep{
		{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich bin gehen nach Hause"}},
		{input: input.Input{Kind: input.KindCommand, Command: input.CommandSpeakLast}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{
		{answer: llm.Answer{
			Verdict:  "wrong",
			Guidance: llm.Guidance{Feedback: llm.BilingualText{MotherTongue: "Fast richtig."}},
			Translation: llm.Translation{
				Full: llm.BilingualText{Target: "Ich gehe nach Hause."},
			},
		}},
	}
	speaker := &fakeVoice{t: t, log: log, clock: clock}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		Speaker:  speaker,
		LLM:      fl,
		Store:    &recordingStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: &recordingListener{},
		Languages: session.Languages{
			MotherTongueCode:   "en",
			TargetLanguageCode: "de",
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if !reflect.DeepEqual(speaker.contents, []string{"practice"}) {
		t.Errorf("speaker contents = %q, want [practice]: the one-shot voices the sentence to say", speaker.contents)
	}
}

func TestListenAgainCarriesTheLastLayer(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: a correct verdict without a target speaks the guidance only — feedback, then
	// scenario — so the last spoken text is the scenario; 'l' replays it and the port must
	// see the scenario's layer again, not a bare language tag.
	src.script = []inputStep{
		{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich möchte ein Brot kaufen"}},
		{input: input.Input{Kind: input.KindCommand, Command: input.CommandListenAgain}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{
		{answer: llm.Answer{
			Verdict: "correct",
			Guidance: llm.Guidance{
				Feedback: llm.BilingualText{MotherTongue: "Sehr gut."},
				Scenario: llm.BilingualText{MotherTongue: "Die Theke rechts bietet alles an."},
			},
		}},
	}
	voice := &fakeVoice{t: t, log: log, clock: clock}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    voice,
		LLM:      fl,
		Store:    &recordingStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: &recordingListener{},
		Languages: session.Languages{
			MotherTongueCode:   "en",
			TargetLanguageCode: "de",
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	wantContents := []string{"feedback", "scenario", "scenario"}
	if !reflect.DeepEqual(voice.contents, wantContents) {
		t.Errorf("spoken contents = %q, want %q: the replay carries the layer of the text it repeats", voice.contents, wantContents)
	}
}
