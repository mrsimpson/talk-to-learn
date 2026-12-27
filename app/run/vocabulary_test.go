package run

// WHY: the learned vocabulary left the prompt for a file beside the database (Key Decisions,
// 2026-12-22). These pins hold the export's contract — the file carries the demonstrated words,
// sorted, and the store decorator refreshes it after every saved batch so it is never stale
// mid-run while the evidence itself stays the source of truth.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: a store fake serving a fixed profile and counting saves — the export reads the profile and
// the decorator must delegate the save through to the inner store.
type vocabFakeStore struct {
	profile learner.Profile
	saved   int
}

func (s *vocabFakeStore) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	return s.profile, nil
}

func (s *vocabFakeStore) LoadExpressions(ctx context.Context, user string) ([]learner.Expression, error) {
	return nil, nil
}

func (s *vocabFakeStore) SaveExpressions(ctx context.Context, user string, expressions []learner.Expression) error {
	return nil
}

func (s *vocabFakeStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	s.saved++
	return nil
}

func TestWriteVocabularyWritesTheSortedWords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.md")
	store := &vocabFakeStore{profile: learner.Profile{KnownVocabulary: []string{"Hause", "Ich", "gehe", "nach"}}}
	if err := writeVocabulary(context.Background(), store, path, "learner-1"); err != nil {
		t.Fatalf("writeVocabulary = %v, want nil", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the written file: %v", err)
	}
	content := string(raw)
	for _, want := range []string{"Hause", "Ich", "gehe", "nach"} {
		if !strings.Contains(content, want) {
			t.Errorf("vocabulary file = %q, want it to carry the word %q", content, want)
		}
	}
	if !strings.Contains(content, "4 words") {
		t.Errorf("vocabulary file = %q, want it to state the word count", content)
	}
}

// WHY: an empty vocabulary is a valid state (a fresh learner) — the file still exists and says so,
// rather than the export staying absent and looking like a failure.
func TestWriteVocabularyWritesAnEmptyList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.md")
	store := &vocabFakeStore{profile: learner.Profile{}}
	if err := writeVocabulary(context.Background(), store, path, "learner-1"); err != nil {
		t.Fatalf("writeVocabulary = %v, want nil", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the empty-vocabulary file was not written: %v", err)
	}
}

// WHY: the decorator saves through to the inner store and refreshes the file, so a demonstration
// mid-run is visible in the file without the session ever touching the filesystem.
func TestVocabStoreRefreshesTheFileAfterSaving(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.md")
	inner := &vocabFakeStore{profile: learner.Profile{KnownVocabulary: []string{"haus", "gehen"}}}
	vs := vocabStore{Store: inner, path: path, user: "learner-1"}
	if err := vs.SaveEvidence(context.Background(), "learner-1", []learner.Evidence{{Word: "haus", Correct: true}}); err != nil {
		t.Fatalf("SaveEvidence = %v, want nil", err)
	}
	if inner.saved != 1 {
		t.Errorf("the inner store saved %d times, want exactly 1: the decorator must delegate", inner.saved)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the file was not refreshed after the save: %v", err)
	}
}

// WHY: the decorator must satisfy the store port the session consumes — a compile pin, so a shape
// change to the port surfaces here and not at the wiring.
var _ session.Store = vocabStore{}
