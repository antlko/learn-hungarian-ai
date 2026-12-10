-- +goose Up

-- ─────────────────────────────────────────────────────────────────────────
-- «Подготовка к экзамену» (ADR-096). Where the learner is on each exam ticket.
-- The topics themselves are an embedded catalogue (internal/exam); this table
-- holds only the learner's own marks. No FSRS, no cards, no scheduling:
-- "due" is a plain rule over rehearsed_at. Learner data: exported and
-- imported with the profile.
-- ─────────────────────────────────────────────────────────────────────────
CREATE TABLE exam_progress (
    user_id     INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    track       TEXT    NOT NULL CHECK (track IN ('language', 'culture')),
    topic_code  TEXT    NOT NULL,
    state       TEXT    NOT NULL DEFAULT 'learning' CHECK (state IN ('learning', 'ready')),
    step        INTEGER NOT NULL DEFAULT 0,
    quiz_best   INTEGER,
    quiz_total  INTEGER,
    rehearsed_at TEXT,
    updated_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    PRIMARY KEY (user_id, track, topic_code)
);

-- +goose Down
DROP TABLE exam_progress;
