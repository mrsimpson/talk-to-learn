package session_test

// WHY: the conductor tags every spoken text with its language — the practice sentence is the
// target language, the guidance the mother tongue — and the voice picks the speaker for it. The
// machine's content layer is the conductor's signal at speak time: practice is the target
// language, the guidance layers are the mother tongue.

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

func TestSessionTagsTheSpokenLanguage(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: a wrong verdict speaks the feedback (the mother tongue) and then the target as the
	// practice sentence (the target language) — two speaks, two languages, one turn.
	src.script = []inputStep{
		{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich bin gehen nach Hause"}},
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
