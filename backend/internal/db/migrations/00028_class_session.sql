-- +goose Up

-- ─────────────────────────────────────────────────────────────────────────
-- «Занятия» (ADR-104): live lessons with a teacher. The learner's own diary:
-- when a class is, how long it was, what they wrote about it. NOT a lesson of
-- the app (that word means grammar_topic). Time here is entered by hand and is
-- never written to daily_log. Dates are local 'YYYY-MM-DD', start_time 'HH:MM'
-- (no timezone). suggestions_* hold the last «what to review» answer, labelled
-- with its source. Learner data: exported and imported with the profile.
-- ─────────────────────────────────────────────────────────────────────────
CREATE TABLE class_session (
    id                 INTEGER PRIMARY KEY,
    user_id            INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    title              TEXT    NOT NULL DEFAULT '',
    kind               TEXT    NOT NULL DEFAULT 'individual' CHECK (kind IN ('individual', 'group')),
    date               TEXT    NOT NULL,
    start_time         TEXT    NOT NULL,
    planned_min        INTEGER NOT NULL CHECK (planned_min BETWEEN 5 AND 600),
    actual_min         INTEGER CHECK (actual_min IS NULL OR actual_min BETWEEN 0 AND 600),
    status             TEXT    NOT NULL DEFAULT 'planned' CHECK (status IN ('planned', 'held', 'skipped')),
    notes              TEXT    NOT NULL DEFAULT '',
    suggestions_json   TEXT,
    suggestions_model  TEXT,
    suggestions_source TEXT,
    suggestions_at     TEXT,
    created_at         TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at         TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_class_session_user_date ON class_session (user_id, date);

-- +goose Down
DROP TABLE class_session;
