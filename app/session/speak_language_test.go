package session_test

// WHY: the conductor tags every spoken text with its language — the practice sentence is the
// target language, the guidance the mother tongue — and the voice picks the speaker for it. The
// Practice marker the machine carries is the conductor's only signal at speak time, and it is
// exactly the right one: guidance is never practice, practice is never guidance.

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestSessionTagsTheSpokenLanguage(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: a wrong verdict speaks the feedback (the mother tongue) and then the target as the
	// practice sentence (the target language) — two speaks, two languages, one turn.
	src.script = []inputStep{
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich bin gehen nach Hause"}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{
		{answer: session.LLMAnswer{
			Verdict:  "wrong",
			Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Fast richtig."}},
			Translation: session.Translation{
				Full: session.BilingualText{Target: "Ich gehe nach Hause."},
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

	want := []string{"en", "de"}
	if !reflect.DeepEqual(voice.languages, want) {
		t.Errorf("spoken languages = %q, want %q: the feedback is the mother tongue, the practice sentence the target", voice.languages, want)
	}
}
