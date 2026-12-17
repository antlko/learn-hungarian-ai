// Package stats aggregates learner progress: the daily ledger, the streak, the
// mastery heatmap and the checkpoints.
package stats

import (
	"database/sql"
	"fmt"
	"sort"
	"time"

	"tanulom/internal/db"
)

// The streak. [R14] — .claude/research/14-motivation.md, as amended by ADR-102:
//
//	"A streak you can keep by opening the app for 30 seconds is a streak that
//	 measures nothing."
//
// ADR-102 keeps that sentence and drops the other half of the old rule. A day
// counts when the learner worked for the stated streak minutes (default 15) —
// real, reported active time from any loop — whether or not the review queue
// was emptied. The queue is a backlog, not a daily obligation. daily_log rows
// are written as the learner works (see Record); Met applies the rule; the
// streak walks backwards until a day fails. A day with no row breaks the streak.
//
// Stars are a separate, quieter measure: 1 at the streak minutes, 3 at the
// daily GOAL (review.dailyMinutes), 2 at the midpoint. They never touch the streak.

// MaxStars is the most a day can earn: 3, at the daily goal.
const MaxStars = 3

// Day is one day's ledger.
type Day struct {
	Day     string  `json:"day"`
	Reviews int     `json:"reviews"`
	Drills  int     `json:"drills"`
	Trials  int     `json:"trials"`
	ListenS float64 `json:"listenS"`
	// ReadS is time spent in the reader, reported the same clamped way
	// listening is. Carried separately from ActiveMs so the statistics screen
	// can say where an hour went rather than only how long it was.
	ReadS    float64 `json:"readS"`
	ActiveMs int64   `json:"activeMs"`
	DueLeft  int     `json:"dueLeft"`
	Human    bool    `json:"human"`
	// Stars is 0..3, derived from ActiveMs against the daily goal; filled by
	// ApplyStars, not stored.
	Stars int `json:"stars"`
}

// Met applies the streak rule at a given streak-minutes threshold (ADR-102).
func (d Day) Met(streakMinutes int) bool {
	return d.ActiveMs >= int64(streakMinutes)*60*1000
}

// StarThresholds are the minutes for 1, 2 and 3 stars: the streak minutes, the
// midpoint rounded up, and the daily goal. If the streak minutes are not below
// the goal the thresholds collapse onto the goal (non-decreasing, 3 stars at
// the goal).
func StarThresholds(streakMinutes, goalMinutes int) [3]int {
	t1 := streakMinutes
	if t1 > goalMinutes {
		t1 = goalMinutes
	}
	return [3]int{t1, (t1 + goalMinutes + 1) / 2, goalMinutes}
}

// StarsFor is how many star thresholds the day's active time reached (0..3).
func StarsFor(activeMs int64, streakMinutes, goalMinutes int) int {
	if goalMinutes <= 0 {
		return 0
	}
	n := 0
	for _, m := range StarThresholds(streakMinutes, goalMinutes) {
		if m > 0 && activeMs >= int64(m)*60*1000 {
			n++
		}
	}
	return n
}

// ApplyStars fills Day.Stars for every row.
func ApplyStars(days []Day, streakMinutes, goalMinutes int) {
	for i := range days {
		days[i].Stars = StarsFor(days[i].ActiveMs, streakMinutes, goalMinutes)
	}
}

type Store struct {
	db *sql.DB
	// now is the clock; tests replace it.
	now func() time.Time
}

func NewStore(db *sql.DB) *Store { return &Store{db: db, now: time.Now} }

// classMsByDay is the time of the learner's live classes that are already over,
// per local day, in ms (ADR-104, amended). A class counts as held once its time
// has passed — nobody confirms it — and leaves the numbers when it is deleted
// from the calendar. Read on the fly, never written to daily_log, so editing or
// deleting a class can never leave a stale total behind.
func (s *Store) classMsByDay(userID int64) (map[string]int64, error) {
	now := s.now()
	rows, err := s.db.Query(`SELECT date, start_time, planned_min, actual_min FROM class_session
		WHERE user_id = ? AND date <= ?`, userID, now.AddDate(0, 0, 1).Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("class time: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var date, start string
		var planned int
		var actual sql.NullInt64
		if err := rows.Scan(&date, &start, &planned, &actual); err != nil {
			return nil, err
		}
		c := db.ClassSession{Date: date, StartTime: start, PlannedMin: planned}
		if actual.Valid {
			v := int(actual.Int64)
			c.ActualMin = &v
		}
		if c.Ended(now) {
			out[date] += int64(c.EffectiveMin()) * 60 * 1000
		}
	}
	return out, rows.Err()
}

// Record folds one graded interaction into today's row. `kind` selects the
// counter; durations accumulate into active_ms; dueLeft overwrites (it is the
// state at this moment, not a sum).
func (s *Store) Record(userID int64, day string, kind string, durationMs int64, dueLeft int) error {
	col := map[string]string{
		"review": "reviews", "drill": "drills",
	}[kind]
	if col == "" {
		return fmt.Errorf("unknown interaction kind %q", kind)
	}
	_, err := s.db.Exec(`
		INSERT INTO daily_log (user_id, day, `+col+`, active_ms, due_left, updated_at)
		VALUES (?,?,1,?,?,?)
		ON CONFLICT(user_id, day) DO UPDATE SET
		  `+col+` = `+col+` + 1,
		  active_ms = active_ms + excluded.active_ms,
		  due_left = excluded.due_left,
		  updated_at = excluded.updated_at`,
		userID, day, durationMs, dueLeft, db.FmtTime(time.Now()))
	if err != nil {
		return fmt.Errorf("record %s: %w", kind, err)
	}
	return nil
}

// RecordListening folds heard seconds into today's row. Listening time counts
// toward the streak minutes: it is real work.
func (s *Store) RecordListening(userID int64, day string, seconds float64) error {
	_, err := s.db.Exec(`
		INSERT INTO daily_log (user_id, day, listen_s, active_ms, updated_at)
		VALUES (?,?,?,?,?)
		ON CONFLICT(user_id, day) DO UPDATE SET
		  listen_s = listen_s + excluded.listen_s,
		  active_ms = active_ms + excluded.active_ms,
		  updated_at = excluded.updated_at`,
		userID, day, seconds, int64(seconds*1000), db.FmtTime(time.Now()))
	return err
}

// RecordReading folds seconds spent with a text into today's row.
//
// Reading counts toward the minutes obligation for the same reason listening
// does: it is real work, and the app that told a learner otherwise was simply
// wrong about their day. Clamped by the caller, exactly like listening — see
// handlers_texts.go — because the only thing standing between "read for a
// minute" and "left the tab open" is that clamp.
func (s *Store) RecordReading(userID int64, day string, seconds float64) error {
	_, err := s.db.Exec(`
		INSERT INTO daily_log (user_id, day, read_s, active_ms, updated_at)
		VALUES (?,?,?,?,?)
		ON CONFLICT(user_id, day) DO UPDATE SET
		  read_s = read_s + excluded.read_s,
		  active_ms = active_ms + excluded.active_ms,
		  updated_at = excluded.updated_at`,
		userID, day, seconds, int64(seconds*1000), db.FmtTime(time.Now()))
	return err
}

// AttestHuman records the learner's claim that live practice happened today.
// The app cannot verify this and the streak ignores it — it exists for the
// checkpoint diagnostic. See [R14] and the Loop 4 honesty rule.
func (s *Store) AttestHuman(userID int64, day string, happened bool) error {
	v := 0
	if happened {
		v = 1
	}
	_, err := s.db.Exec(`
		INSERT INTO daily_log (user_id, day, human, updated_at) VALUES (?,?,?,?)
		ON CONFLICT(user_id, day) DO UPDATE SET
		  human = excluded.human, updated_at = excluded.updated_at`,
		userID, day, v, db.FmtTime(time.Now()))
	return err
}

// Days loads the ledger newest-first, up to limit.
func (s *Store) Days(userID int64, limit int) ([]Day, error) {
	if limit <= 0 {
		limit = 400
	}
	rows, err := s.db.Query(`
		SELECT day, reviews, drills, trials, listen_s, read_s, active_ms, due_left, human
		  FROM daily_log WHERE user_id = ? ORDER BY day DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("load daily log: %w", err)
	}
	defer rows.Close()
	var out []Day
	for rows.Next() {
		var d Day
		var human int
		if err := rows.Scan(&d.Day, &d.Reviews, &d.Drills, &d.Trials,
			&d.ListenS, &d.ReadS, &d.ActiveMs, &d.DueLeft, &human); err != nil {
			return nil, err
		}
		d.Human = human == 1
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.withClasses(userID, out, limit)
}

// withClasses adds finished class time to the ledger rows (newest first),
// creating a row for a day that has only a class, and keeps the newest `limit`.
func (s *Store) withClasses(userID int64, days []Day, limit int) ([]Day, error) {
	ms, err := s.classMsByDay(userID)
	if err != nil || len(ms) == 0 {
		return days, err
	}
	idx := map[string]int{}
	for i, d := range days {
		idx[d.Day] = i
	}
	for day, v := range ms {
		if i, ok := idx[day]; ok {
			days[i].ActiveMs += v
		} else {
			days = append(days, Day{Day: day, ActiveMs: v})
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Day > days[j].Day })
	if len(days) > limit {
		days = days[:limit]
	}
	return days, nil
}

// StarsTotal sums stars over the whole ledger, not just the recent window.
func (s *Store) StarsTotal(userID int64, streakMinutes, goalMinutes int) (int, error) {
	rows, err := s.db.Query(`SELECT day, active_ms FROM daily_log WHERE user_id = ?`, userID)
	if err != nil {
		return 0, fmt.Errorf("stars total: %w", err)
	}
	defer rows.Close()
	perDay := map[string]int64{}
	for rows.Next() {
		var day string
		var ms int64
		if err := rows.Scan(&day, &ms); err != nil {
			return 0, err
		}
		perDay[day] += ms
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	cls, err := s.classMsByDay(userID)
	if err != nil {
		return 0, err
	}
	for day, v := range cls {
		perDay[day] += v
	}
	n := 0
	for _, ms := range perDay {
		n += StarsFor(ms, streakMinutes, goalMinutes)
	}
	return n, nil
}

// Totals is the whole-ledger sum of time worked: every `active_ms` ever
// recorded, and the number of days that have any. Not a score and not a goal —
// a plain accumulation of measured activity, shown on Today.
type Totals struct {
	ActiveMs   int64 `json:"activeMs"`
	ActiveDays int   `json:"activeDays"`
}

// Totals sums the ledger (plus finished classes) over all days, not just the recent window.
func (s *Store) Totals(userID int64) (Totals, error) {
	rows, err := s.db.Query(`SELECT day, active_ms FROM daily_log WHERE user_id = ?`, userID)
	if err != nil {
		return Totals{}, fmt.Errorf("ledger totals: %w", err)
	}
	defer rows.Close()
	perDay := map[string]int64{}
	for rows.Next() {
		var day string
		var ms int64
		if err := rows.Scan(&day, &ms); err != nil {
			return Totals{}, err
		}
		perDay[day] += ms
	}
	if err := rows.Err(); err != nil {
		return Totals{}, err
	}
	cls, err := s.classMsByDay(userID)
	if err != nil {
		return Totals{}, err
	}
	for day, v := range cls {
		perDay[day] += v
	}
	var t Totals
	for _, ms := range perDay {
		t.ActiveMs += ms
		if ms > 0 {
			t.ActiveDays++
		}
	}
	return t, nil
}

// ListeningHours is the learner's accumulated listening volume — the figure
// that unlocks the word-order topics. [R15]
//
// Read from the daily ledger rather than from listen_log, although listen_log
// is the append-only record of what was actually played. The two hold the same
// clamped seconds, but listen_log grows about 240 rows per listening hour while
// this sum is wanted on every curriculum resolve; daily_log answers it from one
// row per day. Hours still only accumulate from reported playback — nothing
// here lets them be claimed.
func (s *Store) ListeningHours(userID int64) (float64, error) {
	var seconds float64
	err := s.db.QueryRow(
		`SELECT COALESCE(SUM(listen_s),0) FROM daily_log WHERE user_id = ?`,
		userID).Scan(&seconds)
	return seconds / 3600, err
}

// Streak is the computed state.
type Streak struct {
	// Current counts consecutive met days ending today or yesterday — today is
	// allowed to be in progress without breaking the run.
	Current int `json:"current"`
	Best    int `json:"best"`
	// TodayMet reports whether today already counts for the streak.
	TodayMet bool `json:"todayMet"`
	// StarsToday is today's stars (0..3); StarsTotal the sum over every day ever
	// (Store.StarsTotal, not just the 400 rows the streak walks).
	StarsToday int `json:"starsToday"`
	StarsTotal int `json:"starsTotal"`
}

// ComputeStreak walks the ledger. `today` is the user-local YYYY-MM-DD.
func ComputeStreak(days []Day, today string, streakMinutes, goalMinutes int) Streak {
	met := map[string]bool{}
	todayStars := 0
	for _, d := range days {
		met[d.Day] = d.Met(streakMinutes)
		if d.Day == today {
			todayStars = StarsFor(d.ActiveMs, streakMinutes, goalMinutes)
		}
	}
	st := Streak{TodayMet: met[today], StarsToday: todayStars}

	// Current: walk back from today (or yesterday, if today is not yet met —
	// an in-progress day must not read as a broken streak at 9 in the morning).
	cursor, _ := time.Parse("2006-01-02", today)
	if !met[today] {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for {
		key := cursor.Format("2006-01-02")
		if !met[key] {
			break
		}
		st.Current++
		cursor = cursor.AddDate(0, 0, -1)
	}

	// Best: longest run anywhere in the ledger.
	run := 0
	var prev time.Time
	for i := len(days) - 1; i >= 0; i-- { // oldest first
		d := days[i]
		if !d.Met(streakMinutes) {
			run = 0
			continue
		}
		t, err := time.Parse("2006-01-02", d.Day)
		if err != nil {
			continue
		}
		if !prev.IsZero() && t.Sub(prev) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		prev = t
		if run > st.Best {
			st.Best = run
		}
	}
	if st.Current > st.Best {
		st.Best = st.Current
	}
	return st
}

// RecordPractice folds free practice into today's row.
//
// Minutes only, and deliberately no counter of its own in daily_log: the volume
// and accuracy live in practice_log, where they can be reported honestly as
// practice rather than blurred into the review count.
//
// It does NOT write due_left. Practice clears no obligation, so the day's
// standing must be whatever the review queue last left it at — otherwise a
// practice session could refresh a stale zero and hand out a streak nobody
// earned. See [R14] and ADR-019.
func (s *Store) RecordPractice(userID int64, day string, durationMs int64) error {
	_, err := s.db.Exec(`
		INSERT INTO daily_log (user_id, day, active_ms, updated_at)
		VALUES (?,?,?,?)
		ON CONFLICT(user_id, day) DO UPDATE SET
		  active_ms = active_ms + excluded.active_ms,
		  updated_at = excluded.updated_at`,
		userID, day, durationMs, db.FmtTime(time.Now()))
	if err != nil {
		return fmt.Errorf("record practice: %w", err)
	}
	return nil
}
