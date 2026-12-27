package session_test

// WHY: the 's' command (live run 10) — the conversation is text-first, and pressing 's voices the
// last practice sentence (the target-language sentence to say) once, through the on-demand
// Speaker, not the conversation Voice. These tests pin both halves: the one-shot voices the last
// practice sentence in the target language, and with no practice sentence yet it drops visibly
// instead of speaking nothing or guessing.

import (
	"context"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
	"github.com/mrsimpson/talk-to-learn/app/session/llm"
)

func TestSpeakLastVoicesTheLastPracticeSentence(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: a wrong verdict presents the target as the practice sentence; the 's' command that
	// follows must voice exactly that sentence — and through the Speaker, the on-demand voice.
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
				Full: llm.BilingualText{Target: "Ich gehe nach Hause.", MotherTongue: "I am going home."},
			},
		}},
	}
	convVoice := &fakeVoice{t: t, log: log, clock: clock}
	speaker := &fakeVoice{t: t, log: log, clock: clock}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    convVoice,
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

	// WHY: the one-shot voiced the practice sentence in the target language through the Speaker.
	if len(speaker.spoken) != 1 || speaker.spoken[0] != "Ich gehe nach Hause." {
		t.Errorf("speaker voiced %q, want exactly the last practice sentence", speaker.spoken)
	}
	if len(speaker.languages) != 1 || speaker.languages[0] != "de" {
		t.Errorf("speaker language = %q, want the target language", speaker.languages)
	}
}

func TestSpeakLastDropsVisiblyWithoutAPracticeSentence(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: no turn has happened, so there is no practice sentence — 's must drop visibly, not
	// speak nothing or invent a sentence.
	src.script = []inputStep{
		{input: input.Input{Kind: input.KindCommand, Command: input.CommandSpeakLast}},
	}
	speaker := &fakeVoice{t: t, log: log, clock: clock}
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		Speaker:  speaker,
		Store:    &recordingStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: listener,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if len(speaker.spoken) != 0 {
		t.Errorf("speaker voiced %q, want nothing: no practice sentence to voice", speaker.spoken)
	}
	dropped := false
	for _, e := range listener.events {
		if e.Kind == events.KindDropped && e.Reason == events.ReasonNothingSpoken {
			dropped = true
		}
	}
	if !dropped {
		t.Errorf("events = %+v, want a visible drop (nothing-spoken)", listener.events)
	}
}
