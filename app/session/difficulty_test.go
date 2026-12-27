package session_test

// WHY: M4 conductor wiring — the capability model's constraints must reach the LLM request, so
// the tutor's replies are constrained to the learner's level. The session loads the stored
// profile once per Run, derives the constraints and stamps them on every scenario request as the
// session-owned Difficulty, which the adapter reads without importing the learner package. The
// judge path carries no difficulty: a repeat is judged against the target it was given.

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

// WHY: a store that returns a profile with known vocabulary, so the derived difficulty is
// distinguishable from the empty-profile default the scripted harness's fake store returns.
type profileStore struct {
	log     *callLog
	profile learner.Profile
	loaded  []string
}

func (s *profileStore) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	s.log.add("store.load-profile")
	s.loaded = append(s.loaded, user)
	return s.profile, nil
}

func (s *profileStore) LoadEvidence(ctx context.Context, user string) ([]learner.Evidence, error) {
	return nil, nil
}

func (s *profileStore) LoadExpressions(ctx context.Context, user string) ([]learner.Expression, error) {
	return nil, nil
}

func (s *profileStore) SaveExpressions(ctx context.Context, user string, expressions []learner.Expression) error {
	return nil
}

func (s *profileStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	s.log.add("store.save-evidence")
	return nil
}

func TestSessionLoadsTheProfileAndCarriesTheDerivedDifficulty(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	src.script = []inputStep{{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich möchte ein Brot kaufen"}}}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{{answer: llm.Answer{
		Verdict:  "correct",
		Guidance: llm.Guidance{Feedback: llm.BilingualText{MotherTongue: "Sehr gut."}},
	}}}
	store := &profileStore{log: log, profile: learner.Profile{
		KnownVocabulary: []string{"brot", "kaufen"},
		ErrorPatterns:   map[string]int{},
	}}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		LLM:      fl,
		Store:    store,
		Clock:    clock,
		Listener: &recordingListener{},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := awaitRun(t, startRun(s, ctx)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if !reflect.DeepEqual(store.loaded, []string{"learner-1"}) {
		t.Errorf("profiles loaded for %v, want exactly the session's user, once", store.loaded)
	}
	for _, c := range log.calls {
		if c == "store.save-evidence" {
			t.Error("store.save-evidence was called: evidence saving stays deferred until the adaptation loop's evidence effect")
		}
	}
	want := llm.Difficulty{Level: "A1", MaxSentenceWords: 6}
	if len(fl.difficulties) != 1 {
		t.Fatalf("recorded %d LLM requests, want exactly the one scenario turn", len(fl.difficulties))
	}
	if !reflect.DeepEqual(fl.difficulties[0], want) {
		t.Errorf("scenario request difficulty = %+v, want %+v: the derived constraints must ride the request", fl.difficulties[0], want)
	}
}

// WHY: the judge compares the repeat against the target, not against the learner's difficulty, so
// the judge request carries the zero Difficulty. The scenario request of the same run carries the
// default derivation of the empty profile (A1, six words, no known vocabulary).
func TestJudgeRequestsCarryNoDifficulty(t *testing.T) {
	v := loadVector(t, "scripted_judge_nearmiss.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if len(got.llm.difficulties) != 2 {
		t.Fatalf("recorded %d LLM requests, want the scenario turn and the judge", len(got.llm.difficulties))
	}
	if !reflect.DeepEqual(got.llm.difficulties[0], llm.Difficulty{Level: "A1", MaxSentenceWords: 6}) {
		t.Errorf("scenario request difficulty = %+v, want the empty-profile default", got.llm.difficulties[0])
	}
	if !reflect.DeepEqual(got.llm.difficulties[1], llm.Difficulty{}) {
		t.Errorf("judge request difficulty = %+v, want the zero value: a repeat is judged against its target, not the learner's difficulty", got.llm.difficulties[1])
	}
}
