package db

import (
	"database/sql"
	"fmt"
	"time"
)

// «Занятия» (ADR-104): the learner's live classes with a teacher, migration
// 00028. Every call is scoped by user: another learner's id is ErrNotFound.
// Nothing here touches daily_log or any scheduling table.

// ClassSession is one class.
type ClassSession struct {
	ID          int64
	Title       string
	Kind        string // individual | group | self
	Date        string // YYYY-MM-DD
	StartTime   string // HH:MM
	PlannedMin  int
	ActualMin   *int
	Status      string // planned | held | skipped
	Notes       string
	Suggestions string // raw JSON of the last suggestion, "" when none
	SuggestionsModel,
	SuggestionsSource string
	SuggestionsAt time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// EffectiveMin is the actual length when set, the planned one otherwise.
func (c ClassSession) EffectiveMin() int {
	if c.ActualMin != nil {
		return *c.ActualMin
	}
	return c.PlannedMin
}

// Ended reports whether the class is over at `now` (local clock): it starts at
// Date+StartTime and lasts EffectiveMin. A class counts as held once it ended;
// nobody has to confirm it (ADR-104, amended). A malformed time is never over.
func (c ClassSession) Ended(now time.Time) bool {
	start, err := time.ParseInLocation("2006-01-02 15:04", c.Date+" "+c.StartTime, now.Location())
	if err != nil {
		return false
	}
	return !start.Add(time.Duration(c.EffectiveMin()) * time.Minute).After(now)
}

const classCols = `id, title, kind, date, start_time, planned_min, actual_min, status, notes,
	suggestions_json, suggestions_model, suggestions_source, suggestions_at, created_at, updated_at`

func scanClass(r rowScanner) (ClassSession, error) {
	var c ClassSession
	var actual sql.NullInt64
	var sj, sm, ss, sa, ca, ua sql.NullString
	if err := r.Scan(&c.ID, &c.Title, &c.Kind, &c.Date, &c.StartTime, &c.PlannedMin, &actual, &c.Status,
		&c.Notes, &sj, &sm, &ss, &sa, &ca, &ua); err != nil {
		return ClassSession{}, err
	}
	if actual.Valid {
		v := int(actual.Int64)
		c.ActualMin = &v
	}
	c.Suggestions, c.SuggestionsModel, c.SuggestionsSource = sj.String, sm.String, ss.String
	c.SuggestionsAt, c.CreatedAt, c.UpdatedAt = ParseTime(sa), ParseTime(ca), ParseTime(ua)
	return c, nil
}

// CreateClass stores a new class and returns it. Callers validate.
func (d *DB) CreateClass(userID int64, c ClassSession) (ClassSession, error) {
	now := FmtTime(time.Now())
	var id int64
	err := d.QueryRow(`
		INSERT INTO class_session (user_id, title, kind, date, start_time, planned_min, actual_min, status, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		userID, c.Title, c.Kind, c.Date, c.StartTime, c.PlannedMin, c.ActualMin, c.Status, c.Notes, now, now).Scan(&id)
	if err != nil {
		return ClassSession{}, fmt.Errorf("create class: %w", err)
	}
	return d.Class(userID, id)
}

// Class loads one class; ErrNotFound when it is not the user's.
func (d *DB) Class(userID, id int64) (ClassSession, error) {
	c, err := scanClass(d.QueryRow(`SELECT `+classCols+` FROM class_session WHERE user_id = ? AND id = ?`, userID, id))
	if err == sql.ErrNoRows {
		return ClassSession{}, ErrNotFound
	}
	if err != nil {
		return ClassSession{}, fmt.Errorf("class: %w", err)
	}
	return c, nil
}

// Classes lists the user's classes with from <= date <= to, in calendar order.
func (d *DB) Classes(userID int64, from, to string) ([]ClassSession, error) {
	rows, err := d.Query(`SELECT `+classCols+` FROM class_session
		WHERE user_id = ? AND date >= ? AND date <= ? ORDER BY date, start_time, id`, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("list classes: %w", err)
	}
	defer rows.Close()
	var out []ClassSession
	for rows.Next() {
		c, err := scanClass(rows)
		if err != nil {
			return nil, fmt.Errorf("scan class: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpdateClass writes the editable fields (not the suggestions) of a class.
func (d *DB) UpdateClass(userID int64, c ClassSession) (ClassSession, error) {
	res, err := d.Exec(`UPDATE class_session SET title = ?, kind = ?, date = ?, start_time = ?, planned_min = ?,
		actual_min = ?, status = ?, notes = ?, updated_at = ? WHERE user_id = ? AND id = ?`,
		c.Title, c.Kind, c.Date, c.StartTime, c.PlannedMin, c.ActualMin, c.Status, c.Notes,
		FmtTime(time.Now()), userID, c.ID)
	if err != nil {
		return ClassSession{}, fmt.Errorf("update class: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ClassSession{}, ErrNotFound
	}
	return d.Class(userID, c.ID)
}

// SetClassSuggestions replaces the stored «what to review» answer.
func (d *DB) SetClassSuggestions(userID, id int64, rawJSON, model, source string, at time.Time) (ClassSession, error) {
	res, err := d.Exec(`UPDATE class_session SET suggestions_json = ?, suggestions_model = ?, suggestions_source = ?,
		suggestions_at = ?, updated_at = ? WHERE user_id = ? AND id = ?`,
		rawJSON, model, source, FmtTime(at), FmtTime(time.Now()), userID, id)
	if err != nil {
		return ClassSession{}, fmt.Errorf("set class suggestions: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ClassSession{}, ErrNotFound
	}
	return d.Class(userID, id)
}

// DeleteClass removes a class; ErrNotFound when it is not the user's.
func (d *DB) DeleteClass(userID, id int64) error {
	res, err := d.Exec(`DELETE FROM class_session WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return fmt.Errorf("delete class: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
