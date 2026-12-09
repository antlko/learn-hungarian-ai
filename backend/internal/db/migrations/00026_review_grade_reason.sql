-- +goose Up

-- Why an answer was rated as it was: 'accent_length' | 'accent_quality' |
-- 'hint' | 'none'. NULL means unknown — every row written before this column
-- exists. Nothing is backfilled or rewritten: replay uses the stored `rating`,
-- never this, so old logs replay bit for bit (ADR-090).
ALTER TABLE review_log ADD COLUMN grade_reason TEXT;

-- +goose Down
ALTER TABLE review_log DROP COLUMN grade_reason;
