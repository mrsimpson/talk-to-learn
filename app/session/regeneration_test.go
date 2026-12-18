package session_test

// WHY: M4 adaptation loop — a scenario reply whose practice sentence exceeds the difficulty
// target is regenerated at most once. The regeneration carries the rejected sentence so the
// model can replace it, and the second answer is used whatever its length, so a reply can never
// loop the LLM. The judge path never regenerates: a repeat is judged against its target.

import (
	"context"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the empty profile derives the A1 default — a six-word cap — so the test's sentences are
// measured against it without a custom store.
func TestSessionRegeneratesAnOverlongReplyAtMostOnce(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	src.script = []inputStep{{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich möchte ein Brot kaufen"}}}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	// WHY: tooLong runs eight words — over the six-word cap the empty profile derives — so the
	// difficulty check rejects it; fits runs five, within the cap, so the regenerated sentence is
	// the one the machine ends up carrying.
	tooLong := "Ich möchte heute ein ganz frisches Brot kaufen"
	fits := "Ich möchte ein Brot kaufen"
	fl.script = []fakeLLMStep{
		{answer: session.LLMAnswer{
			Verdict:     "wrong",
			Guidance:    session.Guidance{Feedback: session.BilingualText{MotherTongue: "Noch einmal."}},
			Translation: session.Translation{Full: session.BilingualText{Target: tooLong}},
		}},
		{answer: session.LLMAnswer{
			Verdict:     "wrong",
			Guidance:    session.Guidance{Feedback: session.BilingualText{MotherTongue: "Noch einmal."}},
			Translation: session.Translation{Full: session.BilingualText{Target: fits}},
		}},
	}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		LLM:      fl,
		Store:    &profileStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: &recordingListener{},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if len(fl.requests) != 2 {
		t.Fatalf("LLM calls = %d, want 2: the overlong reply must be regenerated once", len(fl.requests))
	}
	if fl.rejected[0] != "" {
		t.Errorf("first request's rejected target = %q, want empty: the first attempt is not a regeneration", fl.rejected[0])
	}
	if fl.rejected[1] != tooLong {
		t.Errorf("regeneration's rejected target = %q, want %q: the regeneration must carry the sentence the difficulty check rejected", fl.rejected[1], tooLong)
	}
	if s.State().Expected != fits {
		t.Errorf("machine carries expected %q, want %q: the regenerated sentence is the one the learner must repeat", s.State().Expected, fits)
	}
}

// WHY: the bound — a second answer that is still overlong stands; the loop does not run a third
// time. Without this the adaptation loop could cost unbounded latency on a stubborn reply.
func TestSessionDoesNotRegenerateAStillOverlongReplyAgain(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	src.script = []inputStep{{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich möchte ein Brot kaufen"}}}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	// WHY: first runs eight words (over the cap, so it triggers the one regeneration); still runs
	// nine — over even after regeneration — proving the loop does not run a third time.
	first := "Ich möchte heute ein ganz frisches Brot kaufen"
	still := "Ich möchte heute ein ganz frisches Brot kaufen bitte"
	fl.script = []fakeLLMStep{
		{answer: session.LLMAnswer{
			Verdict:     "wrong",
			Guidance:    session.Guidance{Feedback: session.BilingualText{MotherTongue: "Noch einmal."}},
			Translation: session.Translation{Full: session.BilingualText{Target: first}},
		}},
		{answer: session.LLMAnswer{
			Verdict:     "wrong",
			Guidance:    session.Guidance{Feedback: session.BilingualText{MotherTongue: "Noch einmal."}},
			Translation: session.Translation{Full: session.BilingualText{Target: still}},
		}},
	}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		LLM:      fl,
		Store:    &profileStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: &recordingListener{},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if len(fl.requests) != 2 {
		t.Fatalf("LLM calls = %d, want exactly 2: regeneration is bounded to one", len(fl.requests))
	}
	if s.State().Expected != still {
		t.Errorf("machine carries expected %q, want %q: the second answer stands even though it is still overlong", s.State().Expected, still)
	}
}

// WHY: the judge compares a repeat against the target it was given — its reply carries no practice
// sentence to regenerate, so the adaptation loop must leave it alone even though the judge request
// carries no difficulty either.
func TestJudgeReplyIsNeverRegenerated(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: a wrong verdict puts the machine into correcting; the near-miss repeat then reaches the
	// judge. This run exercises the judge path under the adaptation loop — the judge's reply
	// carries no practice sentence, so it must not add a call of its own.
	src.script = []inputStep{
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich bin gehen nach Hause"}},
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich gehe nach Hause bitte"}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{
		{answer: session.LLMAnswer{
			Verdict:     "wrong",
			Guidance:    session.Guidance{Feedback: session.BilingualText{MotherTongue: "Fast."}},
			Translation: session.Translation{Full: session.BilingualText{Target: "Ich gehe nach Hause"}},
		}},
		{answer: session.LLMAnswer{
			Verdict:  "correct",
			Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Gut gemacht, das war fast perfect auf Deutsch."}},
		}},
	}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		LLM:      fl,
		Store:    &profileStore{log: log, profile: learner.NewProfile()},
		Clock:    clock,
		Listener: &recordingListener{},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if len(fl.requests) != 2 {
		t.Fatalf("LLM calls = %d, want 2: the scenario turn and the judge, no regeneration", len(fl.requests))
	}
	for i, r := range fl.rejected {
		if r != "" {
			t.Errorf("request %d carried rejected target %q, want empty: the judge is never regenerated", i, r)
		}
	}
}
