package stats

import "testing"

// ADR-102: a day counts for the streak when its active minutes reach the streak
// threshold — whether or not the queue was cleared. Activity below the
// threshold does not count, an in-progress today does not break the run, a gap
// does.
func TestStreakCountsMinutesNotTheQueue(t *testing.T) {
	const minutes = 15
	mkDay := func(day string, activeMin int, dueLeft int) Day {
		return Day{Day: day, ActiveMs: int64(activeMin) * 60_000, DueLeft: dueLeft}
	}

	days := []Day{ // newest first, as the store returns them
		mkDay("2026-08-22", 5, 0),  // today: started, not enough minutes yet
		mkDay("2026-08-21", 45, 0), // met
		mkDay("2026-08-20", 40, 0), // met
		mkDay("2026-08-19", 20, 3), // 3 cards still due: counts all the same
		mkDay("2026-08-18", 14, 0), // one minute short: breaks
		mkDay("2026-08-17", 31, 0), // met
		mkDay("2026-08-16", 33, 0), // met
	}

	st := ComputeStreak(days, "2026-08-22", minutes, 90)
	if st.TodayMet {
		t.Error("5 minutes is not 15 — today is not met")
	}
	if st.Current != 3 {
		t.Errorf("current = %d, want 3 (the 18th, 14 minutes, broke the run)", st.Current)
	}
	if st.Best != 3 {
		t.Errorf("best = %d, want 3", st.Best)
	}

	days[0] = mkDay("2026-08-22", 15, 0)
	st = ComputeStreak(days, "2026-08-22", minutes, 90)
	if !st.TodayMet || st.Current != 4 {
		t.Errorf("after the day completes: current = %d, met=%v, want 4/true", st.Current, st.TodayMet)
	}
}

func TestStarsAreThreeThresholds(t *testing.T) {
	// 15 / 53 / 90 at the defaults.
	if got := StarThresholds(15, 90); got != [3]int{15, 53, 90} {
		t.Errorf("thresholds = %v", got)
	}
	cases := []struct{ min, want int }{{0, 0}, {14, 0}, {15, 1}, {52, 1}, {53, 2}, {89, 2}, {90, 3}, {900, 3}}
	for _, c := range cases {
		if got := StarsFor(int64(c.min)*60_000, 15, 90); got != c.want {
			t.Errorf("%d min -> %d stars, want %d", c.min, got, c.want)
		}
	}
	if StarsFor(10_000_000, 15, 0) != 0 {
		t.Error("a zero goal must not give stars")
	}
	// Streak minutes at or above the goal: thresholds collapse onto the goal.
	if got := StarThresholds(120, 90); got != [3]int{90, 90, 90} {
		t.Errorf("degenerate thresholds = %v", got)
	}
	if StarsFor(89*60_000, 120, 90) != 0 || StarsFor(90*60_000, 120, 90) != 3 {
		t.Error("degenerate stars wrong")
	}
	days := []Day{{Day: "2026-08-22", ActiveMs: 60 * 60_000}, {Day: "2026-08-21", ActiveMs: 10 * 60_000}}
	ApplyStars(days, 15, 90)
	if days[0].Stars != 2 || days[1].Stars != 0 {
		t.Errorf("ApplyStars: %d, %d", days[0].Stars, days[1].Stars)
	}
	if st := ComputeStreak(days, "2026-08-22", 15, 90); st.StarsToday != 2 || st.Current != 1 {
		t.Errorf("streak = %+v", st)
	}
}

// A day with NO row is a day with no work: the streak breaks. This is design,
// not accident — missed days are failure mode №1 in the source plan.
func TestMissingDayBreaksTheStreak(t *testing.T) {
	days := []Day{
		{Day: "2026-08-22", ActiveMs: 60 * 60_000, DueLeft: 0},
		// 2026-08-21 is absent entirely.
		{Day: "2026-08-20", ActiveMs: 60 * 60_000, DueLeft: 0},
		{Day: "2026-08-19", ActiveMs: 60 * 60_000, DueLeft: 0},
	}
	st := ComputeStreak(days, "2026-08-22", 30, 90)
	if st.Current != 1 {
		t.Errorf("current = %d, want 1 — the gap on the 21st broke it", st.Current)
	}
	if st.Best != 2 {
		t.Errorf("best = %d, want 2", st.Best)
	}
}

// Loop 4's attestation is signal for the diagnostic, never a streak input.
func TestHumanAttestationDoesNotFeedTheStreak(t *testing.T) {
	days := []Day{{Day: "2026-08-22", Human: true, ActiveMs: 0, DueLeft: 5}}
	st := ComputeStreak(days, "2026-08-22", 30, 90)
	if st.TodayMet || st.Current != 0 {
		t.Error("attesting live practice must not satisfy the app-side obligations")
	}
}
