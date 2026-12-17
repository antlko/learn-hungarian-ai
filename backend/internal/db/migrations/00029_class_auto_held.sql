-- +goose Up

-- «Занятия» (ADR-104, amended): a class is held once its time has passed, so
-- «skipped» is gone from the UI. A class once marked skipped keeps its place on
-- the calendar but counts 0 minutes (actual_min = 0); the learner can delete it.
UPDATE class_session SET status = 'planned', actual_min = 0 WHERE status = 'skipped';

-- +goose Down
SELECT 1;
