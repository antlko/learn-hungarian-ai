package api

import (
	"errors"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/gofiber/fiber/v3"

	"tanulom/internal/db"
	"tanulom/internal/exam"
)

// «Подготовка к экзамену» (ADR-096). Content is the embedded catalogue; the
// only write is the learner's own mark on a ticket. No card, no FSRS state, no
// schedule: "due" is the plain rule below.

const (
	// examRehearsalDays is how long a ready ticket stays off the list.
	examRehearsalDays = 7
	// examTodayMax caps the suggested list.
	examTodayMax = 4
	// examMockPerTopic is how many questions the culture mock draws per topic.
	examMockPerTopic = 2
	examMaxStep      = 4
	examMaxQuiz      = 100
)

func examErr(status int, key string) error { return fiber.NewError(status, key) }

func examTrack(c fiber.Ctx) (string, error) {
	switch t := c.Params("track"); t {
	case exam.TrackLanguage, exam.TrackCulture:
		return t, nil
	}
	return "", examErr(fiber.StatusNotFound, "exam.errors.notFound")
}

func examProgressDTO(p *db.ExamProgress, now time.Time) ExamProgressDTO {
	if p == nil {
		return ExamProgressDTO{State: "new", Due: true}
	}
	out := ExamProgressDTO{State: p.State, Step: p.Step, QuizBest: p.QuizBest, QuizTotal: p.QuizTotal}
	if !p.RehearsedAt.IsZero() {
		out.RehearsedAt = p.RehearsedAt.UTC().Format(time.RFC3339)
	}
	out.Due = p.State != "ready" || p.RehearsedAt.IsZero() ||
		now.Sub(p.RehearsedAt) >= examRehearsalDays*24*time.Hour
	return out
}

// examToday picks up to examTodayMax tickets to repeat: those already started
// (oldest rehearsal first), then ready ones gone stale, then untouched ones in
// catalogue order. A suggestion, never a lock.
func examToday(topics []ExamTopicSummaryDTO) []string {
	rank := func(p ExamProgressDTO) int {
		switch {
		case p.State == "learning":
			return 0
		case p.State == "ready":
			return 1
		}
		return 2
	}
	var due []ExamTopicSummaryDTO
	for _, t := range topics {
		if t.Progress.Due {
			due = append(due, t)
		}
	}
	sort.SliceStable(due, func(i, j int) bool {
		a, b := due[i].Progress, due[j].Progress
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		return a.RehearsedAt < b.RehearsedAt // RFC 3339 in UTC sorts as time; "" first
	})
	out := []string{}
	for _, t := range due {
		if len(out) == examTodayMax {
			break
		}
		out = append(out, t.Code)
	}
	return out
}

func buildExamTrack(topics []ExamTopicSummaryDTO) ExamTrackDTO {
	tr := ExamTrackDTO{Topics: topics, Total: len(topics), Today: examToday(topics)}
	for _, t := range topics {
		if t.Progress.State == "ready" {
			tr.Ready++
		}
	}
	return tr
}

func examDaysLeft(examDate string, now time.Time) (days *int, past bool) {
	if examDate == "" {
		return nil, false
	}
	d, err := time.ParseInLocation("2006-01-02", examDate, now.Location())
	if err != nil {
		return nil, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if d.Before(today) {
		return nil, true
	}
	n := int(d.Sub(today).Round(24*time.Hour).Hours() / 24)
	return &n, false
}

func (s *Server) examMarks(userID int64) (map[string]*db.ExamProgress, error) {
	rows, err := s.db.ExamProgressFor(userID)
	if err != nil {
		return nil, err
	}
	m := make(map[string]*db.ExamProgress, len(rows))
	for i := range rows {
		m[rows[i].Track+"/"+rows[i].TopicCode] = &rows[i]
	}
	return m, nil
}

func (s *Server) handleExam(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	cat, err := exam.Load()
	if err != nil {
		return err
	}
	marks, err := s.examMarks(u.ID)
	if err != nil {
		return err
	}
	now := time.Now()
	var lang, cult []ExamTopicSummaryDTO
	for _, t := range cat.Language {
		lang = append(lang, ExamTopicSummaryDTO{Code: t.Code, Order: t.Order, Title: t.Title,
			Progress: examProgressDTO(marks[exam.TrackLanguage+"/"+t.Code], now)})
	}
	for _, t := range cat.Culture {
		cult = append(cult, ExamTopicSummaryDTO{Code: t.Code, Order: t.Order, Title: t.Title,
			Progress: examProgressDTO(marks[exam.TrackCulture+"/"+t.Code], now)})
	}
	date := s.Config().Curriculum.ExamDate
	days, past := examDaysLeft(date, now)
	return c.JSON(ExamResponse{
		ExamDate: date, DaysLeft: days, Past: past,
		Language: buildExamTrack(lang), Culture: buildExamTrack(cult), Formats: cat.Formats,
	})
}

func (s *Server) handleExamTopic(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	track, err := examTrack(c)
	if err != nil {
		return err
	}
	cat, err := exam.Load()
	if err != nil {
		return err
	}
	code := c.Params("code")
	marks, err := s.examMarks(u.ID)
	if err != nil {
		return err
	}
	prog := examProgressDTO(marks[track+"/"+code], time.Now())
	if track == exam.TrackLanguage {
		t, ok := cat.LanguageTopic(code)
		if !ok {
			return examErr(fiber.StatusNotFound, "exam.errors.notFound")
		}
		return c.JSON(ExamLanguageTopicResponse{Topic: t, Progress: prog})
	}
	t, ok := cat.CultureTopic(code)
	if !ok {
		return examErr(fiber.StatusNotFound, "exam.errors.notFound")
	}
	return c.JSON(ExamCultureTopicResponse{Topic: t, Progress: prog})
}

func (s *Server) handleExamCultureMock(c fiber.Ctx) error {
	cat, err := exam.Load()
	if err != nil {
		return err
	}
	out := ExamCultureMockResponse{Questions: []ExamMockQuestionDTO{}}
	for _, t := range cat.Culture {
		for _, i := range rand.Perm(len(t.Quiz))[:min(examMockPerTopic, len(t.Quiz))] {
			out.Questions = append(out.Questions, ExamMockQuestionDTO{Topic: t.Code, Quiz: t.Quiz[i]})
		}
	}
	return c.JSON(out)
}

func (s *Server) handleExamProgress(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	track, err := examTrack(c)
	if err != nil {
		return err
	}
	cat, err := exam.Load()
	if err != nil {
		return err
	}
	code := c.Params("code")
	var known bool
	if track == exam.TrackLanguage {
		_, known = cat.LanguageTopic(code)
	} else {
		_, known = cat.CultureTopic(code)
	}
	if !known {
		return examErr(fiber.StatusNotFound, "exam.errors.notFound")
	}
	var req ExamProgressRequest
	if err := c.Bind().JSON(&req); err != nil {
		return examErr(fiber.StatusBadRequest, "invalid request body")
	}
	if req.State != nil && *req.State != "learning" && *req.State != "ready" {
		return examErr(fiber.StatusBadRequest, "exam.errors.badProgress")
	}
	if req.Step != nil && (*req.Step < 0 || *req.Step > examMaxStep) {
		return examErr(fiber.StatusBadRequest, "exam.errors.badProgress")
	}
	if (req.QuizBest == nil) != (req.QuizTotal == nil) {
		return examErr(fiber.StatusBadRequest, "exam.errors.badProgress")
	}
	if req.QuizBest != nil && (*req.QuizTotal < 1 || *req.QuizTotal > examMaxQuiz || *req.QuizBest < 0 || *req.QuizBest > *req.QuizTotal) {
		return examErr(fiber.StatusBadRequest, "exam.errors.badProgress")
	}
	now := time.Now()
	patch := db.ExamProgressPatch{State: req.State, Step: req.Step, QuizBest: req.QuizBest, QuizTotal: req.QuizTotal, Rehearsed: req.Rehearsed}
	if err := s.db.PatchExamProgress(u.ID, track, code, patch, now); err != nil {
		return err
	}
	marks, err := s.examMarks(u.ID)
	if err != nil {
		return err
	}
	if m := marks[track+"/"+code]; m != nil {
		return c.JSON(examProgressDTO(m, now))
	}
	return errors.New("exam progress vanished after a write")
}
