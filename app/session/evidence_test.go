package session_test

// WHY: M4 evidence effect, the conductor side — the machine signals a demonstrated target with
// EffectRecordEvidence; the conductor turns the sentence into word evidence, grows the in-session
// capability model (later requests in this run prefer the now-known words) and saves the evidence
// through the store. The machine stays language-blind; interpreting the sentence is the
// conductor's job.

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: a store fake that captures what the conductor saves — so a test can pin the evidence
// without a real database — and serves a fixed starting profile.
type recordingStore struct {
	log      *callLog
	profile  learner.Profile
	saved    [][]learner.Evidence
	saveUser []string
}

func (s *recordingStore) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	s.log.add("store.load-profile")
	return s.profile, nil
}

func (s *recordingStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	s.log.add("store.save-evidence")
	s.saved = append(s.saved, evidence)
	s.saveUser = append(s.saveUser, user)
	return nil
}

func TestSessionRecordsDemonstratedVocabularyInSessionAndStore(t *testing.T) {
	log := &callLog{}
	clock := newFakeClock()
	src := &fakeSource{log: log, clock: clock}
	// WHY: a wrong verdict puts the machine into correcting; the learner then repeats the target
	// and it matches by the fast path — the demonstration the conductor must record. A third turn
	// follows so the next scenario request shows the in-session vocabulary the demonstration grew.
	src.script = []inputStep{
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich bin gehen nach Hause"}},
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich gehe nach Hause."}},
		{input: session.Input{Kind: session.InputTurnEnd, Text: "Ich möchte einen Kaffee"}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{
		{answer: session.LLMAnswer{
			Verdict:     "wrong",
			Guidance:    session.Guidance{Feedback: session.BilingualText{MotherTongue: "Fast."}},
			Translation: session.Translation{Full: session.BilingualText{Target: "Ich gehe nach Hause."}},
		}},
		{answer: session.LLMAnswer{
			Verdict:  "correct",
			Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Sehr gut."}},
		}},
		{answer: session.LLMAnswer{
			Verdict:  "correct",
			Guidance: session.Guidance{Feedback: session.BilingualText{MotherTongue: "Gut."}},
		}},
	}
	store := &recordingStore{log: log, profile: learner.NewProfile()}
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

	if len(store.saved) != 1 {
		t.Fatalf("SaveEvidence calls = %d, want exactly 1: the demonstrated target is recorded once", len(store.saved))
	}
	if store.saveUser[0] != "learner-1" {
		t.Errorf("evidence saved for user %q, want the session's user", store.saveUser[0])
	}
	// WHY: the sentence-final period is the model's and whisper's convention, never part of a
	// word, so the saved words must come back clean.
	wantWords := map[string]bool{"Ich": true, "gehe": true, "nach": true, "Hause": true}
	gotWords := map[string]bool{}
	for _, e := range store.saved[0] {
		if !e.Correct {
			t.Errorf("evidence %+v is not marked correct: a demonstrated word was produced correctly", e)
		}
		gotWords[e.Word] = true
	}
	if !reflect.DeepEqual(gotWords, wantWords) {
		t.Errorf("saved words = %v, want %v", gotWords, wantWords)
	}
	// WHY: the demonstration grew the in-session profile, so the next scenario request carries the
	// demonstrated words — the adaptation made visible in the conductor's own constraint projection.
	// Sorted byte-wise: capitals before lowercase.
	if len(fl.difficulties) != 3 {
		t.Fatalf("recorded %d LLM requests, want 3: two scenario turns and the repeat's reaction", len(fl.difficulties))
	}
	wantVocab := []string{"Hause", "Ich", "gehe", "nach"}
	if !reflect.DeepEqual(fl.difficulties[2].Vocabulary, wantVocab) {
		t.Errorf("third request's vocabulary = %v, want %v: the demonstrated words must grow the in-session constraints", fl.difficulties[2].Vocabulary, wantVocab)
	}
}
