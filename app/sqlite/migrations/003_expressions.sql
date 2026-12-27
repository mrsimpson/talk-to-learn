-- WHY: the expressions the learner has met in the sentences they can say, append-only like
-- the evidence: one row per meeting. The list the learner sees is derived from it, so a better way of
-- merging needs no migration.
CREATE TABLE expressions (
    user_id         TEXT NOT NULL,
    target_language TEXT NOT NULL,
    expression      TEXT NOT NULL,
    meaning         TEXT NOT NULL,
    recorded_at     TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX expressions_user_lang ON expressions (user_id, target_language);
