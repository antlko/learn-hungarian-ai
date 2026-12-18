package api

import (
	"net/http"
	"testing"
	"time"
)

// Reading time in the ledger. ADR-044.
//
// The thing being tested is not really the arithmetic — it is that the reader
// counts AT ALL. Before this, an hour with a text moved no counter, so the
// day's obligation went unmet while the learner had been working: `active_ms`
// is one half of stats.Day.Met, and reading was not in it.

func TestReadingCountsTowardTheDaysMinutes(t *testing.T) {
	t.Parallel()
	s, c := newPackedServer(t)

	var before OverviewResponse
	c.json(http.MethodGet, "/api/stats/overview", nil, &before)

	var out ReadingProgressResponse
	resp := c.json(http.MethodPost, "/api/reading/progress",
		map[string]any{"seconds": 45}, &out)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/reading/progress: %d", resp.StatusCode)
	}
	if out.Seconds != 45 {
		t.Errorf("credited %v seconds, want 45", out.Seconds)
	}

	var after OverviewResponse
	c.json(http.MethodGet, "/api/stats/overview", nil, &after)

	gained := after.Today.ActiveMs - before.Today.ActiveMs
	if gained != 45_000 {
		t.Errorf("active_ms gained %d, want 45000 — reading must count toward the "+
			"minutes the streak requires", gained)
	}
	if after.Today.ReadS != 45 {
		t.Errorf("read_s = %v, want 45 — the split is what lets the chart say "+
			"where an hour went", after.Today.ReadS)
	}
	_ = s
}

// The clamp is the whole defence against a tab left open: the server cannot
// see whether anyone is looking at the screen, so it makes a lying client
// cheap rather than impossible.
func TestOneReportCannotMintMoreThanAMinute(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)

	var out ReadingProgressResponse
	c.json(http.MethodPost, "/api/reading/progress",
		map[string]any{"seconds": 86_400}, &out)
	if out.Seconds != maxReportSeconds {
		t.Errorf("credited %v seconds for a day-long report, want %d",
			out.Seconds, maxReportSeconds)
	}

	var ov OverviewResponse
	c.json(http.MethodGet, "/api/stats/overview", nil, &ov)
	if ov.Today.ActiveMs > maxReportSeconds*1000 {
		t.Errorf("a single report credited %d ms", ov.Today.ActiveMs)
	}
}

// An idle tick is the normal case, not a failure: the client reports on a
// timer and most ticks carry nothing.
func TestAnIdleTickIsAcceptedAndCreditsNothing(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)

	var out ReadingProgressResponse
	resp := c.json(http.MethodPost, "/api/reading/progress",
		map[string]any{"seconds": 0}, &out)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("an idle tick should be accepted, got %d", resp.StatusCode)
	}
	if out.Seconds != 0 {
		t.Errorf("credited %v for an idle tick", out.Seconds)
	}

	var ov OverviewResponse
	c.json(http.MethodGet, "/api/stats/overview", nil, &ov)
	if ov.Today.ActiveMs != 0 {
		t.Errorf("an idle tick credited %d ms", ov.Today.ActiveMs)
	}
}

// `?days=` picks the window. The DEFAULT is 90 — the widest the chart offers —
// because the chart switches 7/30/90 client-side and the response therefore has
// to carry enough rows for the widest of them. Anything unrecognised gets the
// default rather than an error: a stale client should get a chart, not a
// failure.
func TestTheDayWindowIsClampedToTheRangesTheChartOffers(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]int{
		"":         90,
		"7":        7,
		"30":       30,
		"90":       90,
		"365":      365,
		"10000":    90,
		"nonsense": 90,
		"-5":       90,
	} {
		if got := dayWindow(raw); got != want {
			t.Errorf("dayWindow(%q) = %d, want %d", raw, got, want)
		}
	}
}

// Writing time (ADR-102): counts toward active_ms only — not read_s, not due_left.
func TestWritingTimeCountsMinutesOnly(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)

	var out ReadingProgressResponse
	if resp := c.json(http.MethodPost, "/api/writing/time", map[string]any{"seconds": 500}, &out); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/writing/time: %d", resp.StatusCode)
	}
	if out.Seconds != 60 || out.ActiveMs != 60_000 {
		t.Errorf("clamp: credited %v s / %d ms, want 60 / 60000", out.Seconds, out.ActiveMs)
	}
	var ov OverviewResponse
	c.json(http.MethodGet, "/api/stats/overview", nil, &ov)
	if ov.Today.ActiveMs != 60_000 || ov.Today.ReadS != 0 {
		t.Errorf("ledger: activeMs=%d readS=%v, want 60000 / 0", ov.Today.ActiveMs, ov.Today.ReadS)
	}
}

// Grammar time (ADR-105): same credit as writing time, a separate route.
func TestGrammarTimeCountsMinutesOnly(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	var out ReadingProgressResponse
	if resp := c.json(http.MethodPost, "/api/grammar/time", map[string]any{"seconds": 30}, &out); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/grammar/time: %d", resp.StatusCode)
	}
	var ov OverviewResponse
	c.json(http.MethodGet, "/api/stats/overview", nil, &ov)
	if ov.Today.ActiveMs != 30_000 || ov.Today.ReadS != 0 {
		t.Errorf("ledger: activeMs=%d readS=%v, want 30000 / 0", ov.Today.ActiveMs, ov.Today.ReadS)
	}
}

// Stars and the streak are separate measures (ADR-102): 20 minutes keeps the
// streak and earns the first star; the goal (90) earns the third.
func TestStreakMinutesAndStars(t *testing.T) {
	t.Parallel()
	s, c := newPackedServer(t)
	day := localDay(time.Now())
	put := func(ms int64) {
		if _, err := s.db.Exec(`INSERT INTO daily_log (user_id, day, active_ms, updated_at)
			SELECT id, ?, ?, '2026-01-01T00:00:00.000Z' FROM user LIMIT 1
			ON CONFLICT(user_id, day) DO UPDATE SET active_ms = excluded.active_ms`, day, ms); err != nil {
			t.Fatal(err)
		}
	}
	var ov OverviewResponse
	put(20 * 60_000)
	c.json(http.MethodGet, "/api/stats/overview", nil, &ov)
	if !ov.Streak.TodayMet || ov.Streak.Current != 1 || ov.Streak.StarsToday != 1 || ov.Today.Stars != 1 {
		t.Errorf("20 min: %+v today=%+v", ov.Streak, ov.Today)
	}
	put(100 * 60_000)
	c.json(http.MethodGet, "/api/stats/overview", nil, &ov)
	if ov.Streak.StarsToday != 3 || ov.Streak.StarsTotal != 3 || ov.Today.Stars != 3 {
		t.Errorf("100 min: %+v today=%+v", ov.Streak, ov.Today)
	}
}
