package session_test

// WHY: M4 evidence effect, the conductor side — the machine signals a demonstrated target with
// EffectRecordEvidence; the conductor turns the sentence into word evidence, grows the in-session
// capability model (surfaced through the difficulty event the conductor publishes — the prompt no
// longer carries the words, they live in a file beside the database) and saves the evidence
// through the store. The machine stays language-blind; interpreting the sentence is the
// conductor's job.

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
	"github.com/mrsimpson/talk-to-learn/app/session/llm"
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

func (s *recordingStore) LoadEvidence(ctx context.Context, user string) ([]learner.Evidence, error) {
	return nil, nil
}

func (s *recordingStore) LoadExpressions(ctx context.Context, user string) ([]learner.Expression, error) {
	return nil, nil
}

func (s *recordingStore) SaveExpressions(ctx context.Context, user string, expressions []learner.Expression) error {
	return nil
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
	// continues the scenario afterwards; the demonstration's in-session growth is observed through
	// the difficulty event below, not through a request (the words left the prompt).
	src.script = []inputStep{
		{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich bin gehen nach Hause"}},
		{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich gehe nach Hause."}},
		{input: input.Input{Kind: input.KindTurnEnd, Text: "Ich möchte einen Kaffee"}},
	}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	fl.script = []fakeLLMStep{
		{answer: llm.Answer{
			Verdict:     "wrong",
			Guidance:    llm.Guidance{Feedback: llm.BilingualText{MotherTongue: "Fast."}},
			Translation: llm.Translation{Full: llm.BilingualText{Target: "Ich gehe nach Hause."}},
		}},
		{answer: llm.Answer{
			Verdict:  "correct",
			Guidance: llm.Guidance{Feedback: llm.BilingualText{MotherTongue: "Sehr gut."}},
		}},
		{answer: llm.Answer{
			Verdict:  "correct",
			Guidance: llm.Guidance{Feedback: llm.BilingualText{MotherTongue: "Gut."}},
		}},
	}
	store := &recordingStore{log: log, profile: learner.NewProfile()}
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		LLM:      fl,
		Store:    store,
		Clock:    clock,
		Listener: listener,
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
	// WHY: the learned vocabulary left the prompt — it lives in a file beside the database now — so
	// the demonstration's in-session growth is no longer observable on a request. It is observed
	// where the vocabulary still surfaces: the difficulty event the conductor publishes after
	// recording the evidence (the TUI panel's source). The demonstrated words, sorted byte-wise
	// (capitals before lowercase), must appear in one of them.
	wantVocab := []string{"Hause", "Ich", "gehe", "nach"}
	var grownFound bool
	for _, e := range listener.events {
		if e.Kind == events.KindDifficulty && reflect.DeepEqual(e.Words, wantVocab) {
			grownFound = true
		}
	}
	if !grownFound {
		t.Errorf("no difficulty event carries the demonstrated words %v: the in-session capability model must grow when the learner demonstrates the target", wantVocab)
	}
}
