package db

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// «Подготовка к экзамену» (ADR-096): the learner's marks on exam tickets,
// migration 00027. Plain rows; nothing here is scheduling.

// ExamProgress is one learner's mark on one ticket.
type ExamProgress struct {
	Track       string
	TopicCode   string
	State       string // learning | ready
	Step        int
	QuizBest    *int
	QuizTotal   *int
	RehearsedAt time.Time // zero when never
}

// ExamProgressPatch is a partial update. A nil field is left as it was.
// Quiz sets the result of a finished quiz: the best score of the same size is
// kept. Rehearsed stamps rehearsed_at with the current time.
type ExamProgressPatch struct {
	State     *string
	Step      *int
	QuizBest  *int
	QuizTotal *int
	Rehearsed bool
}

// ExamProgressFor lists every ticket the user has a mark on.
func (d *DB) ExamProgressFor(userID int64) ([]ExamProgress, error) {
	rows, err := d.Query(`
		SELECT track, topic_code, state, step, quiz_best, quiz_total, rehearsed_at
		FROM exam_progress WHERE user_id = ? ORDER BY track, topic_code`, userID)
	if err != nil {
		return nil, fmt.Errorf("list exam progress: %w", err)
	}
	defer rows.Close()
	var out []ExamProgress
	for rows.Next() {
		var p ExamProgress
		var best, total sql.NullInt64
		var re sql.NullString
		if err := rows.Scan(&p.Track, &p.TopicCode, &p.State, &p.Step, &best, &total, &re); err != nil {
			return nil, fmt.Errorf("scan exam progress: %w", err)
		}
		if best.Valid {
			v := int(best.Int64)
			p.QuizBest = &v
		}
		if total.Valid {
			v := int(total.Int64)
			p.QuizTotal = &v
		}
		p.RehearsedAt = ParseTime(re)
		out = append(out, p)
	}
	return out, rows.Err()
}

// PatchExamProgress creates the row when missing (state learning) and applies
// the patch in one transaction. Callers validate ranges.
func (d *DB) PatchExamProgress(userID int64, track, code string, patch ExamProgressPatch, now time.Time) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stamp := FmtTime(now)
	if _, err := tx.Exec(`
		INSERT INTO exam_progress (user_id, track, topic_code, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, track, topic_code) DO NOTHING`, userID, track, code, stamp); err != nil {
		return fmt.Errorf("create exam progress: %w", err)
	}
	if patch.State != nil {
		if _, err := tx.Exec(`UPDATE exam_progress SET state = ? WHERE user_id = ? AND track = ? AND topic_code = ?`,
			*patch.State, userID, track, code); err != nil {
			return fmt.Errorf("set exam state: %w", err)
		}
	}
	if patch.Step != nil {
		if _, err := tx.Exec(`UPDATE exam_progress SET step = ? WHERE user_id = ? AND track = ? AND topic_code = ?`,
			*patch.Step, userID, track, code); err != nil {
			return fmt.Errorf("set exam step: %w", err)
		}
	}
	if patch.QuizBest != nil && patch.QuizTotal != nil {
		var best, total sql.NullInt64
		err := tx.QueryRow(`SELECT quiz_best, quiz_total FROM exam_progress WHERE user_id = ? AND track = ? AND topic_code = ?`,
			userID, track, code).Scan(&best, &total)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read exam quiz: %w", err)
		}
		if !best.Valid || !total.Valid || total.Int64 != int64(*patch.QuizTotal) || int64(*patch.QuizBest) > best.Int64 {
			if _, err := tx.Exec(`UPDATE exam_progress SET quiz_best = ?, quiz_total = ? WHERE user_id = ? AND track = ? AND topic_code = ?`,
				*patch.QuizBest, *patch.QuizTotal, userID, track, code); err != nil {
				return fmt.Errorf("set exam quiz: %w", err)
			}
		}
	}
	if patch.Rehearsed {
		if _, err := tx.Exec(`UPDATE exam_progress SET rehearsed_at = ? WHERE user_id = ? AND track = ? AND topic_code = ?`,
			stamp, userID, track, code); err != nil {
			return fmt.Errorf("stamp exam rehearsal: %w", err)
		}
	}
	if _, err := tx.Exec(`UPDATE exam_progress SET updated_at = ? WHERE user_id = ? AND track = ? AND topic_code = ?`,
		stamp, userID, track, code); err != nil {
		return fmt.Errorf("touch exam progress: %w", err)
	}
	return tx.Commit()
}
