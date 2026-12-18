-- +goose Up

-- «Занятия» (ADR-104, amended): a third kind, 'self' — the learner's own study,
-- logged by hand. SQLite cannot alter a CHECK, so the table is rebuilt; nothing
-- references class_session.
CREATE TABLE class_session_new (
    id                 INTEGER PRIMARY KEY,
    user_id            INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    title              TEXT    NOT NULL DEFAULT '',
    kind               TEXT    NOT NULL DEFAULT 'individual' CHECK (kind IN ('individual', 'group', 'self')),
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
INSERT INTO class_session_new SELECT * FROM class_session;
DROP TABLE class_session;
ALTER TABLE class_session_new RENAME TO class_session;
CREATE INDEX idx_class_session_user_date ON class_session (user_id, date);

-- +goose Down
SELECT 1;
