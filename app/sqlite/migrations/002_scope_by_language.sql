-- WHY: the learned vocabulary and the reached difficulty are properties of the TARGET language —
-- practising Spanish must not surface the German words demonstrated in practice, and a Spanish
-- profile must not inherit a German level. The scoping adds target_language to both tables and
-- keys the profiles by (user, language). Every row that existed before this migration was
-- necessarily created under the locked English→German pair (the pair became configurable only
-- after that pair had run), so the rows backfill as German-target data: a German run keeps its
-- progress, and a Spanish run starts clean.

-- profiles: rebuilt with the composite key — SQLite cannot alter a table's primary key in place.
CREATE TABLE profiles_scoped (
    user_id            TEXT    NOT NULL,
    target_language    TEXT    NOT NULL DEFAULT 'de',
    level              TEXT    NOT NULL DEFAULT '',
    max_sentence_words INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, target_language)
);
INSERT INTO profiles_scoped (user_id, target_language, level, max_sentence_words)
    SELECT user_id, 'de', level, max_sentence_words FROM profiles;
DROP TABLE profiles;
ALTER TABLE profiles_scoped RENAME TO profiles;

-- evidence: the language rides every row; the existing rows are German-target data (see above).
ALTER TABLE evidence ADD COLUMN target_language TEXT NOT NULL DEFAULT 'de';

DROP INDEX evidence_user;
CREATE INDEX evidence_user_lang ON evidence (user_id, target_language);