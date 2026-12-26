-- WHY: the log the practice difficulty is replayed from, append-only like the evidence: one row per
-- first attempt at a practice sentence, and one per run whose difficulty the configuration fixed
-- (pinned, without an outcome). The level and cap are those practised at that moment. An existing
-- database starts with an empty log, so its stored difficulty stays the starting point.
CREATE TABLE attempts (
    user_id            TEXT    NOT NULL,
    target_language    TEXT    NOT NULL,
    run                TEXT    NOT NULL,
    outcome            TEXT    NOT NULL DEFAULT '',
    support            TEXT    NOT NULL DEFAULT '',
    category           TEXT    NOT NULL DEFAULT '',
    level              TEXT    NOT NULL,
    max_sentence_words INTEGER NOT NULL,
    pinned             INTEGER NOT NULL DEFAULT 0,
    recorded_at        TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX attempts_user_lang ON attempts (user_id, target_language);
