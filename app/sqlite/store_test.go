package sqlite_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	_ "modernc.org/sqlite"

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
		s, err := sqlite.New(dbPath, learner.NewProfile(), "de")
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

	seeded, err := sqlite.New(dbPath, learner.Profile{Level: "B1", MaxSentenceWords: 9}, "de")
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
	resumed, err := sqlite.New(dbPath, learner.NewProfile(), "de")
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
	override, err := sqlite.New(dbPath, learner.Profile{Level: "C1"}, "de")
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

// WHY: the learned vocabulary and the reached difficulty are properties of the TARGET language —
// the German words demonstrated in practice must not surface as "known" in a Spanish session, and
// a Spanish profile must not inherit a German level. One database, one user, scoped per language:
// the store instance is the scope (the port is unchanged — the conductor never sees a language).
func TestStoreScopesByTargetLanguage(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "scoped.db")
	ctx := context.Background()
	open := func(lang string, seed learner.Profile) *sqlite.Store {
		s, err := sqlite.New(dbPath, seed, lang)
		if err != nil {
			t.Fatalf("sqlite.New(%q): %v", lang, err)
		}
		return s
	}

	// WHY: the evidence is per language — the same user demonstrates German and Spanish words and
	// neither list may leak into the other language's profile.
	de := open("de", learner.NewProfile())
	defer de.Close()
	if err := de.SaveEvidence(ctx, "learner-1", []learner.Evidence{{Word: "Brot", Correct: true}}); err != nil {
		t.Fatalf("SaveEvidence de: %v", err)
	}
	es := open("es", learner.NewProfile())
	defer es.Close()
	p, err := es.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile es: %v", err)
	}
	if len(p.KnownVocabulary) != 0 {
		t.Errorf("es vocabulary = %v, want empty: the German words must not leak", p.KnownVocabulary)
	}
	if err := es.SaveEvidence(ctx, "learner-1", []learner.Evidence{{Word: "Pan", Correct: true}}); err != nil {
		t.Fatalf("SaveEvidence es: %v", err)
	}
	p, err = es.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile es after its evidence: %v", err)
	}
	if !reflect.DeepEqual(p.KnownVocabulary, []string{"Pan"}) {
		t.Errorf("es vocabulary = %v, want [Pan]", p.KnownVocabulary)
	}
	p, err = de.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile de after the es evidence: %v", err)
	}
	if !reflect.DeepEqual(p.KnownVocabulary, []string{"Brot"}) {
		t.Errorf("de vocabulary = %v, want [Brot]: the Spanish words must not leak", p.KnownVocabulary)
	}

	// WHY: the difficulty is per language too — an explicit level seeds and overrides within one
	// language only: a German B1 stays B1 while the Spanish is set to A1, and the German resumes
	// its own level afterwards.
	deB1 := open("de", learner.Profile{Level: "B1"})
	defer deB1.Close()
	if p, err = deB1.LoadProfile(ctx, "learner-1"); err != nil {
		t.Fatalf("LoadProfile de B1: %v", err)
	}
	if p.Level != "B1" {
		t.Errorf("de level = %q, want the explicit B1", p.Level)
	}
	esA1 := open("es", learner.Profile{Level: "A1"})
	defer esA1.Close()
	if p, err = esA1.LoadProfile(ctx, "learner-1"); err != nil {
		t.Fatalf("LoadProfile es A1: %v", err)
	}
	if p.Level != "A1" {
		t.Errorf("es level = %q, want the explicit A1", p.Level)
	}
	deBack := open("de", learner.NewProfile())
	defer deBack.Close()
	if p, err = deBack.LoadProfile(ctx, "learner-1"); err != nil {
		t.Fatalf("LoadProfile de resumed: %v", err)
	}
	if p.Level != "B1" {
		t.Errorf("de level resumed = %q, want the stored B1: the es A1 must not overwrite it", p.Level)
	}

	// WHY: an empty target language would silently share one scope across all languages — the
	// store must refuse it visibly, like a bad path.
	if _, err := sqlite.New(dbPath, learner.NewProfile(), ""); err == nil {
		t.Error("sqlite.New with an empty target language = nil, want a visible error")
	}
}

// WHY: a database written before the scoping was necessarily created under the locked
// English→German pair — the pair became configurable only after that pair had run — so its rows
// are German-target data: the migration backfills them as "de", a German run finds its progress,
// and a Spanish run starts clean instead of inheriting German words and levels.
func TestStoreMigrationScopesLegacyRowsToGerman(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	ctx := context.Background()

	// WHY: the legacy database is built by hand — the 001 schema as it stood before the scoping
	// migration, recorded as applied, with one German profile and its evidence.
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open the legacy db: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (datetime('now')))`,
		`INSERT INTO schema_migrations (version) VALUES ('001_init.sql')`,
		`CREATE TABLE profiles (user_id TEXT PRIMARY KEY, level TEXT NOT NULL DEFAULT '', max_sentence_words INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO profiles (user_id, level, max_sentence_words) VALUES ('learner-1', 'B1', 9)`,
		`CREATE TABLE evidence (user_id TEXT NOT NULL, word TEXT NOT NULL, correct INTEGER NOT NULL, error_pattern TEXT NOT NULL DEFAULT '', recorded_at TEXT NOT NULL DEFAULT (datetime('now')))`,
		`INSERT INTO evidence (user_id, word, correct) VALUES ('learner-1', 'Brot', 1)`,
		`CREATE INDEX evidence_user ON evidence (user_id)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("build the legacy db (%q): %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close the legacy db: %v", err)
	}

	de, err := sqlite.New(dbPath, learner.NewProfile(), "de")
	if err != nil {
		t.Fatalf("sqlite.New de on the legacy db: %v", err)
	}
	defer de.Close()
	p, err := de.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile de on the legacy db: %v", err)
	}
	if !reflect.DeepEqual(p.KnownVocabulary, []string{"Brot"}) || p.Level != "B1" || p.MaxSentenceWords != 9 {
		t.Errorf("de profile = %+v (vocabulary %v), want the legacy progress: B1 / 9 words / [Brot]", p, p.KnownVocabulary)
	}

	es, err := sqlite.New(dbPath, learner.NewProfile(), "es")
	if err != nil {
		t.Fatalf("sqlite.New es on the legacy db: %v", err)
	}
	defer es.Close()
	p, err = es.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile es on the legacy db: %v", err)
	}
	if len(p.KnownVocabulary) != 0 {
		t.Errorf("es vocabulary = %v, want empty: the legacy German words must not leak", p.KnownVocabulary)
	}
	if p.Level == "B1" {
		t.Errorf("es level = %q, want not the legacy German B1", p.Level)
	}
}

// WHY: the compile-time pin — the SQLite store satisfies the session's Store port, so the wiring
// cannot drift from the contract the conductor depends on.
var _ session.Store = (*sqlite.Store)(nil)

// WHY: part of the store contract — the difficulty is a replay of the attempt log, so the log
// comes back complete, oldest first, and only for its user and language.
func TestStoreKeepsTheAttemptLog(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "attempts.db")
	ctx := context.Background()
	open := func(lang string) *sqlite.Store {
		s, err := sqlite.New(dbPath, learner.NewProfile(), lang)
		if err != nil {
			t.Fatalf("sqlite.New(%q): %v", lang, err)
		}
		return s
	}
	rung := learner.Rung{Level: "A2", MaxSentenceWords: 8}
	want := []learner.Attempt{
		{Run: "1", Rung: rung, Pinned: true},
		{Run: "1", Outcome: learner.OutcomeWrong, Support: learner.SupportCued, Category: learner.CategoryVerbForm, Rung: rung},
		{Run: "2", Outcome: learner.OutcomeCorrect, Support: learner.SupportShown, Rung: rung},
	}

	first := open("de")
	for _, a := range want {
		if err := first.SaveAttempt(ctx, "learner-1", a); err != nil {
			t.Fatalf("SaveAttempt: %v", err)
		}
	}
	_ = first.Close()

	de := open("de")
	defer func() { _ = de.Close() }()
	got, err := de.LoadAttempts(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadAttempts: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("attempts after a restart = %+v, want %+v", got, want)
	}
	if other, err := de.LoadAttempts(ctx, "learner-2"); err != nil || len(other) != 0 {
		t.Errorf("another user's attempts = %+v, %v, want none", other, err)
	}
	es := open("es")
	defer func() { _ = es.Close() }()
	if other, err := es.LoadAttempts(ctx, "learner-1"); err != nil || len(other) != 0 {
		t.Errorf("another language's attempts = %+v, %v, want none", other, err)
	}
}

// WHY: a database of the schema before the attempt log keeps its difficulty and vocabulary and
// starts with an empty log.
func TestStoreMigrationAddsTheAttemptLog(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "before-attempts.db")
	ctx := context.Background()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open the old db: %v", err)
	}
	stmts := []string{`CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (datetime('now')))`}
	for _, name := range []string{"001_init.sql", "002_scope_by_language.sql"} {
		script, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		stmts = append(stmts, string(script), `INSERT INTO schema_migrations (version) VALUES ('`+name+`')`)
	}
	stmts = append(stmts,
		`INSERT INTO profiles (user_id, target_language, level, max_sentence_words) VALUES ('learner-1', 'de', 'B1', 9)`,
		`INSERT INTO evidence (user_id, target_language, word, correct) VALUES ('learner-1', 'de', 'Brot', 1)`)
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("build the old db (%q): %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close the old db: %v", err)
	}

	s, err := sqlite.New(dbPath, learner.NewProfile(), "de")
	if err != nil {
		t.Fatalf("sqlite.New on the old db: %v", err)
	}
	defer func() { _ = s.Close() }()
	p, err := s.LoadProfile(ctx, "learner-1")
	if err != nil {
		t.Fatalf("LoadProfile: %v", err)
	}
	if !reflect.DeepEqual(p.KnownVocabulary, []string{"Brot"}) || p.Level != "B1" || p.MaxSentenceWords != 9 {
		t.Errorf("profile = %+v, want the old B1 / 9 words / [Brot]", p)
	}
	log, err := s.LoadAttempts(ctx, "learner-1")
	if err != nil || len(log) != 0 {
		t.Fatalf("attempts of an old db = %+v, %v, want an empty log", log, err)
	}
	if err := s.SaveAttempt(ctx, "learner-1", learner.Attempt{Run: "1", Rung: learner.Rung{Level: "B1", MaxSentenceWords: 9}}); err != nil {
		t.Errorf("SaveAttempt on an old db: %v", err)
	}
}
