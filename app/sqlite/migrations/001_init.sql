-- WHY: the first migration — the capability model's two tables, a user on every row. The profiles
-- table holds the difficulty knobs (the level and the sentence cap); the evidence table is the
-- append-only log of demonstrated words, from which the known vocabulary and error patterns are
-- derived. Plain SQL, owned by no language, applied in order by the store.

CREATE TABLE profiles (
    user_id            TEXT    PRIMARY KEY,
    level              TEXT    NOT NULL DEFAULT '',
    max_sentence_words INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE evidence (
    user_id       TEXT    NOT NULL,
    word          TEXT    NOT NULL,
    correct       INTEGER NOT NULL,
    error_pattern TEXT    NOT NULL DEFAULT '',
    recorded_at   TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX evidence_user ON evidence (user_id);