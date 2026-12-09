package srs

import (
	"testing"
	"time"
)

// ProjectMark dry-runs Good on a copy: it must not touch the state it is given,
// must be deterministic (no fuzz), and must name the NEXT mark only.
func TestProjectMark(t *testing.T) {
	sched := NewScheduler(0.9)
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)

	t.Run("a new card projects the first mark, 20", func(t *testing.T) {
		st := NewCardState(now)
		orig := st
		got := ProjectMark(st, sched, now)
		if got == nil || got.Mark != 20 {
			t.Fatalf("want mark 20, got %+v", got)
		}
		if got.ApproxDate.Before(now) {
			t.Errorf("projected date %v is before now", got.ApproxDate)
		}
		if st != orig {
			t.Error("ProjectMark mutated its input")
		}
		again := ProjectMark(st, sched, now)
		if again == nil || !again.ApproxDate.Equal(got.ApproxDate) {
			t.Errorf("not deterministic: %+v vs %+v", again, got)
		}
	})

	t.Run("a young card projects 70 and later than the 20 mark", func(t *testing.T) {
		st := NewCardState(now)
		at := now
		for range 4 { // walk Good until the card is on days
			next, _, err := sched.Review(st, Good, at)
			if err != nil {
				t.Fatal(err)
			}
			st, at = next, next.Due
		}
		if StageOf(st) != StageYoung && StageOf(st) != StageMature {
			t.Fatalf("setup: card still %v", StageOf(st))
		}
		got := ProjectMark(st, sched, at)
		if StageOf(st) == StageYoung {
			if got == nil || got.Mark != 70 {
				t.Fatalf("young card: want mark 70, got %+v", got)
			}
			if !got.ApproxDate.After(at) {
				t.Errorf("mark 70 date %v not after %v", got.ApproxDate, at)
			}
		}
	})

	t.Run("a card at 100 has no next mark", func(t *testing.T) {
		st := CardState{State: 2, Stability: 400, ScheduledDays: 400, Reps: 20,
			LastReview: now, Due: now.AddDate(1, 0, 0), Difficulty: 4}
		if got := ProjectMark(st, sched, now); got != nil {
			t.Errorf("want nil at 100, got %+v", got)
		}
	})
}

// The scenario from the field, at the engine level: a card on the first
// learning step answered with an accent pass advances (Good); with a hint it
// stays put (Hard); the log row says why.
func TestExplainAccentAdvancesHintRepeats(t *testing.T) {
	e, uid := newEngine(t)
	now := time.Now().UTC()
	_, cards, _ := e.Store().CreateNote(clozeNote(uid), []Direction{Cloze}, now)
	note, _ := e.Store().Note(uid, cards[0].NoteID)

	res, err := e.Answer(uid, cards[0], note, Outcome{Correct: false}, "", now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Explain.StepAfter != 1 || res.Explain.StepTotal != 2 {
		t.Fatalf("setup: want step 1 of 2, got %+v", res.Explain)
	}

	hint, err := e.Answer(uid, res.Card, note, Outcome{Correct: true, UsedHint: true}, "", now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if hint.Rating != Hard || hint.Explain.Reason != ReasonHint || hint.Explain.StepAdvanced ||
		hint.Explain.StepAfter != hint.Explain.StepBefore {
		t.Errorf("hint must be Hard and repeat the step, got %+v", hint.Explain)
	}

	acc, err := e.Answer(uid, hint.Card, note,
		Outcome{Correct: true, Accent: ReasonAccentQuality}, "", now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	x := acc.Explain
	if acc.Rating != Good || x.Reason != ReasonAccentQuality || !x.StepAdvanced ||
		x.ProgressAfter <= x.ProgressBefore || x.NextMark == nil {
		t.Errorf("accent pass must be Good and advance, got %+v", x)
	}

	var reasons []string
	rows, err := e.Store().db.Query(`SELECT COALESCE(grade_reason,'NULL') FROM review_log
		WHERE card_id = ? ORDER BY id`, cards[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			t.Fatal(err)
		}
		reasons = append(reasons, r)
	}
	if got := len(reasons); got != 3 || reasons[1] != "hint" || reasons[2] != "accent_quality" {
		t.Errorf("stored reasons = %v", reasons)
	}
}

// An old-style log — Hard answers on a learning card, which stalled the step —
// must replay exactly as it was lived: replay reads the STORED rating and never
// re-derives one (ADR-090).
func TestReplayOldHardInLearningLogIsUnchanged(t *testing.T) {
	sched := NewScheduler(0.9)
	t0 := time.Date(2026, 2, 1, 8, 0, 0, 0, time.UTC)
	ratings := []Rating{Again, Hard, Hard, Hard, Good, Hard, Good, Good}

	live := NewCardState(t0)
	var steps []ReplayStep
	at := t0
	var stalled bool
	for i, r := range ratings {
		before := live.RemainingSteps
		next, _, err := sched.Review(live, r, at)
		if err != nil {
			t.Fatal(err)
		}
		if i >= 2 && i <= 3 && r == Hard && next.State == 1 && next.RemainingSteps == before {
			stalled = true // the old behaviour this fixture documents
		}
		live = next
		steps = append(steps, ReplayStep{Rating: r, ReviewTime: at})
		at = at.Add(3 * time.Minute)
	}
	if !stalled {
		t.Error("fixture no longer shows Hard stalling a learning step; it documents the old logs")
	}
	got, err := sched.ReplayCard(steps)
	if err != nil {
		t.Fatal(err)
	}
	if got != live {
		t.Errorf("old log replay diverged:\n got  %+v\n want %+v", got, live)
	}
}

// A leech is a LABEL: eight lapses, read off the stored counter, nothing else
// changes (ADR-093).
func TestLeechLabelFollowsLapses(t *testing.T) {
	if LeechLapses != 8 {
		t.Errorf("threshold is the documented 8, got %d", LeechLapses)
	}
	if IsLeech(LeechLapses-1) || !IsLeech(LeechLapses) || !IsLeech(20) {
		t.Error("IsLeech must flip exactly at LeechLapses")
	}
	sched := NewScheduler(0.9)
	now := time.Now()
	st := CardState{State: 3, Lapses: 8, Stability: 2, Reps: 12, LastReview: now, Due: now}
	got := MemoryFor(st, sched, now, false)
	if !got.Leech {
		t.Error("a card with 8 lapses must carry the leech label")
	}
	st.Lapses = 7
	if MemoryFor(st, sched, now, false).Leech {
		t.Error("7 lapses is not a leech")
	}
}
