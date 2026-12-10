package api

import (
	"net/http"
	"testing"
	"time"

	"tanulom/internal/config"
)

// «Подготовка к экзамену» (ADR-096): the catalogue, the learner's marks, and
// the promise that none of it makes a card.

func TestExamListProgressAndIsolation(t *testing.T) {
	t.Parallel()
	srv, c := newPackedServer(t)
	addUser(t, c, "bela@example.com", goodPassword, "learner")
	other := signIn(t, srv, "bela@example.com", goodPassword)

	var ex ExamResponse
	if resp := c.json(http.MethodGet, "/api/exam", nil, &ex); resp.StatusCode != 200 {
		t.Fatalf("exam: %d", resp.StatusCode)
	}
	if ex.Language.Total != 20 || ex.Culture.Total != 6 || ex.Language.Ready != 0 {
		t.Fatalf("totals: %d / %d / ready %d", ex.Language.Total, ex.Culture.Total, ex.Language.Ready)
	}
	if ex.DaysLeft != nil || ex.Past || ex.ExamDate != "" {
		t.Errorf("no exam date set, got %+v %v", ex.DaysLeft, ex.Past)
	}
	if len(ex.Language.Today) != examTodayMax || ex.Language.Topics[0].Progress.State != "new" {
		t.Errorf("today = %v, first state %q", ex.Language.Today, ex.Language.Topics[0].Progress.State)
	}
	if ex.Formats.Culture.Title.Ru == "" {
		t.Error("formats missing")
	}

	// A mark: ready + a finished quiz + a rehearsal.
	state, step, best, total := "ready", 3, 11, 16
	var p ExamProgressDTO
	resp := c.json(http.MethodPut, "/api/exam/culture/history/progress",
		ExamProgressRequest{State: &state, Step: &step, QuizBest: &best, QuizTotal: &total, Rehearsed: true}, &p)
	if resp.StatusCode != 200 || p.State != "ready" || p.Step != 3 || p.QuizBest == nil || *p.QuizBest != 11 || p.RehearsedAt == "" || p.Due {
		t.Fatalf("put: %d %+v", resp.StatusCode, p)
	}
	// A worse later result does not replace the best; a better one does.
	worse := 9
	c.json(http.MethodPut, "/api/exam/culture/history/progress", ExamProgressRequest{QuizBest: &worse, QuizTotal: &total}, &p)
	if *p.QuizBest != 11 {
		t.Errorf("best after a worse run = %d", *p.QuizBest)
	}
	better := 15
	c.json(http.MethodPut, "/api/exam/culture/history/progress", ExamProgressRequest{QuizBest: &better, QuizTotal: &total}, &p)
	if *p.QuizBest != 15 || p.State != "ready" {
		t.Errorf("best after a better run = %d, state %s", *p.QuizBest, p.State)
	}

	c.json(http.MethodGet, "/api/exam", nil, &ex)
	if ex.Culture.Ready != 1 {
		t.Errorf("culture ready = %d", ex.Culture.Ready)
	}
	for _, code := range ex.Culture.Today {
		if code == "history" {
			t.Error("a ticket rehearsed just now is suggested for today")
		}
	}
	// Another learner sees none of it.
	var theirs ExamResponse
	other.json(http.MethodGet, "/api/exam", nil, &theirs)
	if theirs.Culture.Ready != 0 {
		t.Error("progress leaked to another learner")
	}

	var lang ExamLanguageTopicResponse
	if resp := c.json(http.MethodGet, "/api/exam/language/family", nil, &lang); resp.StatusCode != 200 || len(lang.Topic.Answers) != 2 {
		t.Fatalf("language topic: %d", resp.StatusCode)
	}
	var cult ExamCultureTopicResponse
	if resp := c.json(http.MethodGet, "/api/exam/culture/history", nil, &cult); resp.StatusCode != 200 || len(cult.Topic.Quiz) == 0 || cult.Progress.State != "ready" {
		t.Fatalf("culture topic: %d %+v", resp.StatusCode, cult.Progress)
	}

	// Validation and unknown things.
	bad := "done"
	big, neg := 17, -1
	for name, tc := range map[string]struct {
		path string
		req  ExamProgressRequest
		want int
	}{
		"state":    {"/api/exam/language/family/progress", ExamProgressRequest{State: &bad}, 400},
		"step":     {"/api/exam/language/family/progress", ExamProgressRequest{Step: &big}, 400},
		"negative": {"/api/exam/language/family/progress", ExamProgressRequest{Step: &neg}, 400},
		"quiz":     {"/api/exam/culture/history/progress", ExamProgressRequest{QuizBest: &big, QuizTotal: &step}, 400},
		"half":     {"/api/exam/culture/history/progress", ExamProgressRequest{QuizBest: &step}, 400},
		"track":    {"/api/exam/grammar/family/progress", ExamProgressRequest{}, 404},
		"code":     {"/api/exam/language/nope/progress", ExamProgressRequest{}, 404},
	} {
		if resp, _ := c.do(http.MethodPut, tc.path, tc.req); resp.StatusCode != tc.want {
			t.Errorf("%s: status %d, want %d", name, resp.StatusCode, tc.want)
		}
	}
	for _, path := range []string{"/api/exam/language/nope", "/api/exam/grammar/family"} {
		if resp, _ := c.do(http.MethodGet, path, nil); resp.StatusCode != 404 {
			t.Errorf("GET %s: %d, want 404", path, resp.StatusCode)
		}
	}

	var mock ExamCultureMockResponse
	c.json(http.MethodGet, "/api/exam/culture/mock", nil, &mock)
	if len(mock.Questions) != 12 {
		t.Errorf("mock has %d questions, want 12", len(mock.Questions))
	}
}

func TestExamCountdown(t *testing.T) {
	t.Parallel()
	srv, c := newPackedServer(t)
	set := func(d string) {
		if _, err := srv.updateConfig(func(cfg *config.Config) { cfg.Curriculum.ExamDate = d }); err != nil {
			t.Fatal(err)
		}
	}
	day := func(offset int) string { return time.Now().AddDate(0, 0, offset).Format("2006-01-02") }
	var ex ExamResponse
	set(day(30))
	c.json(http.MethodGet, "/api/exam", nil, &ex)
	if ex.DaysLeft == nil || *ex.DaysLeft != 30 || ex.Past {
		t.Errorf("30 days ahead: %v past=%v", ex.DaysLeft, ex.Past)
	}
	set(day(0))
	c.json(http.MethodGet, "/api/exam", nil, &ex)
	if ex.DaysLeft == nil || *ex.DaysLeft != 0 {
		t.Errorf("today: %v", ex.DaysLeft)
	}
	set(day(-3))
	ex = ExamResponse{}
	c.json(http.MethodGet, "/api/exam", nil, &ex)
	if ex.DaysLeft != nil || !ex.Past {
		t.Errorf("past: %v past=%v", ex.DaysLeft, ex.Past)
	}
}

func TestExamMintsNothing(t *testing.T) {
	t.Parallel()
	srv, c := newPackedServer(t)
	tables := []string{"note", "card", "user_gloss", "lemma_state", "morph_state", "review_log",
		"feature_review", "practice_log", "daily_log", "topic_progress", "drill_attempt", "note_origin"}
	count := func() map[string]int {
		out := map[string]int{}
		for _, tb := range tables {
			var n int
			if err := srv.db.QueryRow(`SELECT COUNT(*) FROM ` + tb).Scan(&n); err != nil {
				t.Fatalf("%s: %v", tb, err)
			}
			out[tb] = n
		}
		return out
	}
	before := count()
	state, step, best, total := "ready", 4, 5, 16
	c.do(http.MethodGet, "/api/exam", nil)
	c.do(http.MethodGet, "/api/exam/language/family", nil)
	c.do(http.MethodGet, "/api/exam/culture/mock", nil)
	c.do(http.MethodPut, "/api/exam/language/family/progress", ExamProgressRequest{State: &state, Step: &step, Rehearsed: true})
	c.do(http.MethodPut, "/api/exam/culture/rights/progress", ExamProgressRequest{QuizBest: &best, QuizTotal: &total})
	after := count()
	for tb, n := range before {
		if after[tb] != n {
			t.Errorf("%s changed: %d -> %d", tb, n, after[tb])
		}
	}
}
