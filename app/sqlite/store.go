package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"sort"

	_ "modernc.org/sqlite"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the first implementation of the store port — SQLite with a user and a target language on
// every row, the plain-SQL migrations applied in order, and every query scoped to one (user,
// language) (ADR 0005). The repository owns all the SQL; the conductor only ever sees the port.
// The known vocabulary and error patterns are derived from the evidence log on load, so the log
// stays the single source of truth and a profile survives a restart by replay.
var _ session.Store = (*Store)(nil)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db   *sql.DB
	seed learner.Profile
	lang string
}

// WHY: the seed carries the configured difficulty knobs (the -level / -max-words flags). They seed a
// new profile; an explicitly set knob later overrides the stored one (applySeed), so the flag keeps
// working for a returning learner instead of being shadowed by the persisted default. The target
// language scopes the store: every row belongs to (user, language), so one database holds the
// vocabulary and the difficulty of several languages without any of them leaking into another. An
// empty language is refused — it would silently share one scope across all languages.
func New(dbPath string, seed learner.Profile, targetLanguage string) (*Store, error) {
	if targetLanguage == "" {
		return nil, fmt.Errorf("sqlite: the target language must be configured (an ISO 639-1 code)")
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %s: %w", dbPath, err)
	}
	// WHY: SQLite admits a single writer; one connection keeps a concurrent Load and Save from
	// failing with "database is locked", which a local single-user run never needs more than one.
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, seed: seed, lang: targetLanguage}, nil
}

// WHY: Close releases the file; the run's shutdown calls it so the next run opens cleanly.
func (s *Store) Close() error { return s.db.Close() }

// WHY: the profile is the stored knobs plus the vocabulary and patterns derived from the user's
// evidence in this language. A missing profile row is seeded from the configured knobs, so the
// first run in a language starts at the configured difficulty and every later run resumes it —
// while the other languages keep their own.
func (s *Store) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	if _, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO profiles (user_id, target_language, level, max_sentence_words) VALUES (?, ?, ?, ?)`,
		user, s.lang, s.seed.Level, s.seed.MaxSentenceWords); err != nil {
		return learner.Profile{}, fmt.Errorf("sqlite: seed the profile of %s: %w", user, err)
	}
	if err := s.applySeed(ctx, user); err != nil {
		return learner.Profile{}, err
	}
	var level string
	var maxWords int
	if err := s.db.QueryRowContext(ctx,
		`SELECT level, max_sentence_words FROM profiles WHERE user_id = ? AND target_language = ?`, user, s.lang).
		Scan(&level, &maxWords); err != nil {
		return learner.Profile{}, fmt.Errorf("sqlite: load the profile of %s: %w", user, err)
	}
	evidence, err := s.loadEvidence(ctx, user)
	if err != nil {
		return learner.Profile{}, err
	}
	return learner.Apply(learner.Profile{Level: level, MaxSentenceWords: maxWords}, evidence), nil
}

// WHY: the evidence log is append-only — one row per demonstrated word, the user and the language
// on it — so the history of what the learner produced stays intact and the vocabulary is always
// reproducible, per language.
func (s *Store) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO profiles (user_id, target_language, level, max_sentence_words) VALUES (?, ?, ?, ?)`,
		user, s.lang, s.seed.Level, s.seed.MaxSentenceWords); err != nil {
		return fmt.Errorf("sqlite: seed the profile of %s: %w", user, err)
	}
	for _, e := range evidence {
		correct := 0
		if e.Correct {
			correct = 1
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO evidence (user_id, target_language, word, correct, error_pattern) VALUES (?, ?, ?, ?, ?)`,
			user, s.lang, e.Word, correct, e.ErrorPattern); err != nil {
			return fmt.Errorf("sqlite: record the evidence of %s: %w", user, err)
		}
	}
	return nil
}

// WHY: applySeed writes the explicitly configured knobs over the stored ones — a -level or -max-words
// flag is the learner's explicit choice and persists, in this language only — while an unset knob
// (""/0) leaves the stored value alone, so a plain run resumes the difficulty the learner reached.
func (s *Store) applySeed(ctx context.Context, user string) error {
	if s.seed.Level != "" {
		if _, err := s.db.ExecContext(ctx, `UPDATE profiles SET level = ? WHERE user_id = ? AND target_language = ?`, s.seed.Level, user, s.lang); err != nil {
			return fmt.Errorf("sqlite: apply the level of %s: %w", user, err)
		}
	}
	if s.seed.MaxSentenceWords > 0 {
		if _, err := s.db.ExecContext(ctx, `UPDATE profiles SET max_sentence_words = ? WHERE user_id = ? AND target_language = ?`, s.seed.MaxSentenceWords, user, s.lang); err != nil {
			return fmt.Errorf("sqlite: apply the word cap of %s: %w", user, err)
		}
	}
	return nil
}

func (s *Store) loadEvidence(ctx context.Context, user string) ([]learner.Evidence, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT word, correct, error_pattern FROM evidence WHERE user_id = ? AND target_language = ? ORDER BY rowid`, user, s.lang)
	if err != nil {
		return nil, fmt.Errorf("sqlite: load the evidence of %s: %w", user, err)
	}
	defer rows.Close()
	var evidence []learner.Evidence
	for rows.Next() {
		var word, pattern string
		var correct int
		if err := rows.Scan(&word, &correct, &pattern); err != nil {
			return nil, fmt.Errorf("sqlite: scan the evidence of %s: %w", user, err)
		}
		evidence = append(evidence, learner.Evidence{Word: word, Correct: correct != 0, ErrorPattern: pattern})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate the evidence of %s: %w", user, err)
	}
	return evidence, nil
}

// WHY: the migrations are plain SQL files applied once each, tracked in schema_migrations; a fresh
// database runs them all in order, an existing one runs only what is new. The runner is the only
// thing that knows the file layout — the SQL itself belongs to no language.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`); err != nil {
		return fmt.Errorf("sqlite: create schema_migrations: %w", err)
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("sqlite: read the migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var applied int
		if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name).Scan(&applied); err != nil {
			return fmt.Errorf("sqlite: check the migration %s: %w", name, err)
		}
		if applied > 0 {
			continue
		}
		script, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("sqlite: read the migration %s: %w", name, err)
		}
		if _, err := db.Exec(string(script)); err != nil {
			return fmt.Errorf("sqlite: apply the migration %s: %w", name, err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, name); err != nil {
			return fmt.Errorf("sqlite: record the migration %s: %w", name, err)
		}
	}
	return nil
}

func (s *Store) SaveAttempt(ctx context.Context, user string, a learner.Attempt) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO attempts (user_id, target_language, run, outcome, support, category, level, max_sentence_words, pinned)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user, s.lang, a.Run, a.Outcome, a.Support, a.Category, a.Rung.Level, a.Rung.MaxSentenceWords, a.Pinned); err != nil {
		return fmt.Errorf("sqlite: record the attempt of %s: %w", user, err)
	}
	return nil
}

func (s *Store) LoadAttempts(ctx context.Context, user string) ([]learner.Attempt, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT run, outcome, support, category, level, max_sentence_words, pinned
		 FROM attempts WHERE user_id = ? AND target_language = ? ORDER BY rowid`, user, s.lang)
	if err != nil {
		return nil, fmt.Errorf("sqlite: load the attempts of %s: %w", user, err)
	}
	defer func() { _ = rows.Close() }()
	var attempts []learner.Attempt
	for rows.Next() {
		var a learner.Attempt
		if err := rows.Scan(&a.Run, &a.Outcome, &a.Support, &a.Category, &a.Rung.Level, &a.Rung.MaxSentenceWords, &a.Pinned); err != nil {
			return nil, fmt.Errorf("sqlite: scan the attempts of %s: %w", user, err)
		}
		attempts = append(attempts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate the attempts of %s: %w", user, err)
	}
	return attempts, nil
}
