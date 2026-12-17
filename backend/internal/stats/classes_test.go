package stats

import (
	"path/filepath"
	"testing"
	"time"

	"tanulom/internal/db"
)

// A class counts as held once its time has passed, with nobody confirming it,
// and drops out of the numbers when it is deleted (ADR-104, amended).
func TestFinishedClassesCountInTheLedger(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var uid int64
	if err := d.QueryRow(`SELECT id FROM user LIMIT 1`).Scan(&uid); err != nil {
		if _, err := d.Exec(`INSERT INTO user (email, password_hash, role, created_at) VALUES ('a@b.c','x','learner','2026-01-01T00:00:00Z')`); err != nil {
			t.Skipf("cannot seed a user: %v", err)
		}
		_ = d.QueryRow(`SELECT id FROM user LIMIT 1`).Scan(&uid)
	}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	st := NewStore(d.DB)
	st.now = func() time.Time { return now }

	mk := func(date, start string, min int) db.ClassSession {
		c, err := d.CreateClass(uid, db.ClassSession{Title: "x", Kind: "individual", Date: date, StartTime: start,
			PlannedMin: min, Status: "planned"})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	past := mk("2026-12-16", "10:00", 60)
	mk("2026-12-17", "11:30", 60) // still running at 12:00
	mk("2026-12-18", "10:00", 60) // future

	tot, err := st.Totals(uid)
	if err != nil {
		t.Fatal(err)
	}
	if tot.ActiveMs != 60*60*1000 || tot.ActiveDays != 1 {
		t.Fatalf("totals = %+v, want exactly the finished class", tot)
	}
	days, err := st.Days(uid, 400)
	if err != nil || len(days) != 1 || days[0].Day != "2026-12-16" || days[0].ActiveMs != 60*60*1000 {
		t.Fatalf("days = %+v, %v", days, err)
	}
	if n, _ := st.StarsTotal(uid, 15, 90); n != 2 { // 60 min: 15 and 53 reached
		t.Errorf("stars = %d, want 2", n)
	}
	if err := d.DeleteClass(uid, past.ID); err != nil {
		t.Fatal(err)
	}
	if tot, _ = st.Totals(uid); tot.ActiveMs != 0 {
		t.Errorf("deleted class still counts: %+v", tot)
	}
}
