package sqlite_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/sqlite"
)

// WHY: the store contract — the behaviour every Store implementation must provide, written against
// the port (session.Store) alone so it is shared: a second implementation runs the same checks and
// the acceptance "profile survives a restart" is pinned here, not in SQLite-specific code.
func TestStoreContract(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "store.db")
	open := func() *sqlite.Store {
		s, err := sqlite.New(dbPath, learner.NewProfile())
		if err != nil {
			t.Fatalf("sqlite.New: %v", err)
		}
		return s
	}
	ctx := context.Background()

	t.Run("a fresh store loads an empty vocabulary", func(t *testing.T) {
		s := open()
		defer s.Close()
		p, err := s.LoadProfile(ctx, "fresh")
		if err != nil {
			t.Fatalf("LoadProfile: %v", err)
		}
		if len(p.KnownVocabulary) != 0 {
			t.Errorf("KnownVocabulary = %v, want empty: a fresh store knows nothing", p.KnownVocabulary)
		}
	})

	t.Run("demonstrated words become the known vocabulary", func(t *testing.T) {
		s := open()
		defer s.Close()
		err := s.SaveEvidence(ctx, "demo", []learner.Evidence{
			{Word: "Brot", Correct: true},
			{Word: "ich", Correct: true},
			{Word: "Brot", Correct: true},
		})
		if err != nil {
			t.Fatalf("SaveEvidence: %v", err)
		}
		p, err := s.LoadProfile(ctx, "demo")
		if err != nil {
			t.Fatalf("LoadProfile: %v", err)
		}
		want := []string{"Brot", "ich"}
		if !reflect.DeepEqual(p.KnownVocabulary, want) {
			t.Errorf("KnownVocabulary = %v, want %v", p.KnownVocabulary, want)
		}
	})

	t.Run("evidence is scoped to its user", func(t *testing.T) {
		s := open()
		defer s.Close()
		if err := s.SaveEvidence(ctx, "alice", []learner.Evidence{{Word: "Hallo", Correct: true}}); err != nil {
			t.Fatalf("SaveEvidence: %v", err)
		}
		p, err := s.LoadProfile(ctx, "bob")
		if err != nil {
			t.Fatalf("LoadProfile: %v", err)
		}
		if len(p.KnownVocabulary) != 0 {
			t.Errorf("bob's vocabulary = %v, want empty: alice's words must not leak", p.KnownVocabulary)
		}
	})

	t.Run("the profile survives a restart", func(t *testing.T) {
		first := open()
		if err := first.SaveEvidence(ctx, "restart", []learner.Evidence{
			{Word: "Kaffee", Correct: true},
			{Word: "bitte", Correct: true},
		}); err != nil {
			t.Fatalf("SaveEvidence: %v", err)
		}
		first.Close()

		second := open()
		defer second.Close()
		p, err := second.LoadProfile(ctx, "restart")
		if err != nil {
			t.Fatalf("LoadProfile after restart: %v", err)
		}
		want := []string{"Kaffee", "bitte"}
		if !reflect.DeepEqual(p.KnownVocabulary, want) {
			t.Errorf("KnownVocabulary after restart = %v, want %v: the evidence must persist", p.KnownVocabulary, want)
		}
	})
}

// WHY: the difficulty knobs — the configured level and cap seed a new profile and persist; an
// explicitly configured knob later overrides the stored one (and persists), while an unset knob
// leaves the stored value alone, so a plain run resumes the difficulty the learner reached.
func TestStoreKnobsPersistAndOverride(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "knobs.db")
	ctx := context.Background()

	seeded, err := sqlite.New(dbPath, learner.Profile{Level: "B1", MaxSentenceWords: 9})
	if err != nil {
		t.Fatalf("sqlite.New: %v", err)
	}
	p, err := seeded.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile: %v", err)
	}
	if p.Level != "B1" || p.MaxSentenceWords != 9 {
		t.Errorf("seeded profile = %+v, want level B1 with a 9-word cap", p)
	}
	seeded.Close()

	// WHY: a restart with no configured knobs resumes the persisted ones — the level and cap live in
	// the database now, not in the flags.
	resumed, err := sqlite.New(dbPath, learner.NewProfile())
	if err != nil {
		t.Fatalf("sqlite.New: %v", err)
	}
	defer resumed.Close()
	p, err = resumed.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile after restart: %v", err)
	}
	if p.Level != "B1" || p.MaxSentenceWords != 9 {
		t.Errorf("resumed profile = %+v, want the persisted B1 / 9 words", p)
	}

	// WHY: an explicit -level overrides the stored level and persists; an unset cap keeps the stored
	// 9, so a flag adjusts one knob without resetting the other.
	override, err := sqlite.New(dbPath, learner.Profile{Level: "C1"})
	if err != nil {
		t.Fatalf("sqlite.New: %v", err)
	}
	defer override.Close()
	p, err = override.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile with an explicit level: %v", err)
	}
	if p.Level != "C1" {
		t.Errorf("level = %q, want the explicit C1 to override the stored B1", p.Level)
	}
	if p.MaxSentenceWords != 9 {
		t.Errorf("max_sentence_words = %d, want the stored 9: an unset cap must not reset it", p.MaxSentenceWords)
	}
}

// WHY: the compile-time pin — the SQLite store satisfies the session's Store port, so the wiring
// cannot drift from the contract the conductor depends on.
var _ session.Store = (*sqlite.Store)(nil)
