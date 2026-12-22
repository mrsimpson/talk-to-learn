package run

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the vocabulary file is a derived view per target language — one file per language beside
// the database (vocabulary-de.md, vocabulary-es.md) — so switching pairs never overwrites the
// other language's list, and every file matches the scope of the store that wrote it.
func vocabFilePath(dbPath, targetCode string) string {
	return filepath.Join(filepath.Dir(dbPath), "vocabulary-"+targetCode+".md")
}

// WHY: the learned vocabulary left the prompt — it grew without bound and the learner moved it
// out — and lives here as a readable file beside the database. The store is the source of truth
// (the vocabulary is its evidence log replayed and sorted), so this is a derived view, regenerated
// on every write; the header says so, because a file the learner may wonder about editing is one
// the app rewrites.
func writeVocabulary(ctx context.Context, store session.Store, path, user string) error {
	profile, err := store.LoadProfile(ctx, user)
	if err != nil {
		return fmt.Errorf("run: load the profile for the vocabulary file: %w", err)
	}
	words := profile.KnownVocabulary
	var b strings.Builder
	fmt.Fprintf(&b, "# Learned vocabulary (%d words)\n\n", len(words))
	b.WriteString("The words the learner has demonstrated, sorted. talk-to-learn regenerates this\n" +
		"file beside the database on every run and after every demonstrated repeat; the tutor's\n" +
		"prompt no longer carries this list.\n\n")
	for _, w := range words {
		b.WriteString("- ")
		b.WriteString(w)
		b.WriteString("\n")
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("run: write the vocabulary file %s: %w", path, err)
	}
	return nil
}

// WHY: the decorator keeps the file fresh mid-run. The session knows only the store port, so the
// composition root wraps it: after each saved batch of evidence the vocabulary file is
// regenerated. The save is the source of truth and its error propagates; the refresh is a derived
// view and its error is dropped — a failed refresh leaves the file briefly stale and the next
// run's startup write is strict and rewrites it, so neither may end a live session.
type vocabStore struct {
	session.Store
	path string
	user string
}

func (s vocabStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	if err := s.Store.SaveEvidence(ctx, user, evidence); err != nil {
		return err
	}
	_ = writeVocabulary(ctx, s.Store, s.path, s.user)
	return nil
}
