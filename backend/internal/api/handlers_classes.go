package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"tanulom/internal/curriculum"
	"tanulom/internal/db"
	"tanulom/internal/drill"
	"tanulom/internal/llm"
)

// «Занятия» (ADR-104): the learner's live classes with a teacher. A diary and a
// calendar; the time in it is typed by hand and never reaches daily_log or the
// streak. The suggestion reads the learner's note and names topics; it mints
// nothing, and a test counts the card and scheduling tables around every route.

const (
	classTitleLimit   = 120  // runes
	classNotesLimit   = 8000 // runes
	classMinNotes     = 10   // runes a note needs before it can be read for topics
	classMaxRangeDays = 400
	classMaxSuggest   = 5
	classReasonLimit  = 160 // runes
	classLLMTokens    = 600
	classLLMTemp      = 0.2
)

var classTimeRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

func classErr(status int, key string) error { return fiber.NewError(status, key) }

func classBad(key string) error { return classErr(fiber.StatusBadRequest, key) }

// validClassDate accepts a real calendar date written zero-padded.
func validClassDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return time.Time{}, false
	}
	return t, true
}

func validClassTime(s string) bool { return classTimeRe.MatchString(s) }

func validPlannedMin(n int) bool { return n >= 5 && n <= 600 }
func validActualMin(n int) bool  { return n >= 0 && n <= 600 }

// validateClass checks every field of a complete class; the first problem wins.
func validateClass(c db.ClassSession) error {
	if _, ok := validClassDate(c.Date); !ok {
		return classBad("errors.classesBadDate")
	}
	if !validClassTime(c.StartTime) {
		return classBad("errors.classesBadTime")
	}
	if !validPlannedMin(c.PlannedMin) {
		return classBad("errors.classesBadPlanned")
	}
	if c.ActualMin != nil && !validActualMin(*c.ActualMin) {
		return classBad("errors.classesBadActual")
	}
	if c.Kind != "individual" && c.Kind != "group" && c.Kind != "self" {
		return classBad("errors.classesBadKind")
	}
	switch c.Status {
	case "planned", "held", "skipped":
	default:
		return classBad("errors.classesBadStatus")
	}
	if utf8.RuneCountInString(c.Title) > classTitleLimit {
		return classBad("errors.classesTitleTooLong")
	}
	if utf8.RuneCountInString(c.Notes) > classNotesLimit {
		return classBad("errors.classesNotesTooLong")
	}
	return nil
}

func (s *Server) ownedClass(c fiber.Ctx) (db.User, db.ClassSession, error) {
	u, err := mustUser(c)
	if err != nil {
		return u, db.ClassSession{}, err
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return u, db.ClassSession{}, classErr(fiber.StatusNotFound, "errors.classesNotFound")
	}
	cl, err := s.db.Class(u.ID, id)
	if errors.Is(err, db.ErrNotFound) {
		return u, cl, classErr(fiber.StatusNotFound, "errors.classesNotFound")
	}
	return u, cl, err
}

// classDTO derives the status from the clock: a class is held once its time has
// passed (ADR-104, amended); the stored status is not read.
func classDTO(c db.ClassSession) ClassSessionDTO {
	status := "planned"
	if c.Ended(time.Now()) {
		status = "held"
	}
	d := ClassSessionDTO{
		ID: c.ID, Title: c.Title, Kind: c.Kind, Date: c.Date, StartTime: c.StartTime,
		PlannedMin: c.PlannedMin, ActualMin: c.ActualMin, EffectiveMin: c.EffectiveMin(),
		Status: status, Notes: c.Notes,
		CreatedAt: db.FmtTime(c.CreatedAt), UpdatedAt: db.FmtTime(c.UpdatedAt),
	}
	if c.Suggestions != "" {
		var sg SuggestionsDTO
		if json.Unmarshal([]byte(c.Suggestions), &sg) == nil && sg.Items != nil {
			d.Suggestions = &sg
		}
	}
	return d
}

func (s *Server) handleClassList(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	from, to := c.Query("from"), c.Query("to")
	f, okF := validClassDate(from)
	t, okT := validClassDate(to)
	if !okF || !okT {
		return classBad("errors.classesBadDate")
	}
	if t.Before(f) || int(t.Sub(f).Hours()/24)+1 > classMaxRangeDays {
		return classBad("errors.classesBadRange")
	}
	rows, err := s.db.Classes(u.ID, from, to)
	if err != nil {
		return err
	}
	out := ClassListResponse{Items: make([]ClassSessionDTO, 0, len(rows))}
	for _, r := range rows {
		out.Items = append(out.Items, classDTO(r))
		out.Totals.Count++
		out.Totals.PlannedMin += r.PlannedMin
		if r.Ended(time.Now()) {
			out.Totals.HeldCount++
			out.Totals.HeldMin += r.EffectiveMin()
		}
	}
	return c.JSON(out)
}

func (s *Server) handleClassCreate(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	var req ClassCreateRequest
	if err := decode(c, &req); err != nil {
		return err
	}
	cl := db.ClassSession{
		Title: strings.TrimSpace(req.Title), Kind: req.Kind, Date: req.Date, StartTime: req.StartTime,
		PlannedMin: req.PlannedMin, Status: "planned", Notes: req.Notes,
	}
	if cl.Kind == "" {
		cl.Kind = "individual"
	}
	if err := validateClass(cl); err != nil {
		return err
	}
	created, err := s.db.CreateClass(u.ID, cl)
	if err != nil {
		return err
	}
	c.Status(fiber.StatusCreated)
	return c.JSON(classDTO(created))
}

func (s *Server) handleClassGet(c fiber.Ctx) error {
	_, cl, err := s.ownedClass(c)
	if err != nil {
		return err
	}
	return c.JSON(classDTO(cl))
}

func (s *Server) handleClassPatch(c fiber.Ctx) error {
	u, cl, err := s.ownedClass(c)
	if err != nil {
		return err
	}
	var req ClassPatchRequest
	if err := decode(c, &req); err != nil {
		return err
	}
	if req.ActualMin != nil && req.ClearActualMin {
		return classBad("errors.classesActualConflict")
	}
	if req.Title != nil {
		cl.Title = strings.TrimSpace(*req.Title)
	}
	if req.Kind != nil {
		cl.Kind = *req.Kind
	}
	if req.Date != nil {
		cl.Date = *req.Date
	}
	if req.StartTime != nil {
		cl.StartTime = *req.StartTime
	}
	if req.PlannedMin != nil {
		cl.PlannedMin = *req.PlannedMin
	}
	if req.ActualMin != nil {
		v := *req.ActualMin
		cl.ActualMin = &v
	}
	if req.ClearActualMin {
		cl.ActualMin = nil
	}
	if req.Notes != nil {
		cl.Notes = *req.Notes
	}
	if err := validateClass(cl); err != nil {
		return err
	}
	saved, err := s.db.UpdateClass(u.ID, cl)
	if errors.Is(err, db.ErrNotFound) {
		return classErr(fiber.StatusNotFound, "errors.classesNotFound")
	}
	if err != nil {
		return err
	}
	return c.JSON(classDTO(saved))
}

func (s *Server) handleClassDelete(c fiber.Ctx) error {
	u, cl, err := s.ownedClass(c)
	if err != nil {
		return err
	}
	if err := s.db.DeleteClass(u.ID, cl.ID); err != nil && !errors.Is(err, db.ErrNotFound) {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// classSuggestSystem is the model's brief. Versioned prose lives with the other
// prompts; keep in step with .claude/prompts if one is added.
const classSuggestSystem = `You help a learner of Hungarian choose grammar topics to review after a lesson with a teacher. ` +
	`You get the learner's own notes about what they studied and a list of topics, one per line as "code — title". ` +
	`Pick up to 5 topics from that list that REVIEW what the notes say was studied, or that sit right next to it. ` +
	`Use the codes exactly as listed; never invent one. ` +
	`Answer with a JSON object of the form {"topics":[{"code":"...","reason":"one short sentence"}]} and no other text. ` +
	`Write each reason in the requested language, under 120 characters.`

type classLLMAnswer struct {
	Topics []struct {
		Code   string `json:"code"`
		Reason string `json:"reason"`
	} `json:"topics"`
}

// parseClassLLM digs the JSON object out of a model's answer and keeps only
// valid, unique codes from the curriculum, in the model's order, at most
// classMaxSuggest. ok is false when nothing valid is left.
func parseClassLLM(answer string, valid func(code string) bool) (codes, reasons []string, ok bool) {
	start, end := strings.IndexByte(answer, '{'), strings.LastIndexByte(answer, '}')
	if start < 0 || end <= start {
		return nil, nil, false
	}
	var a classLLMAnswer
	if json.Unmarshal([]byte(answer[start:end+1]), &a) != nil {
		return nil, nil, false
	}
	seen := map[string]bool{}
	for _, t := range a.Topics {
		code := strings.TrimSpace(t.Code)
		if code == "" || seen[code] || !valid(code) {
			continue
		}
		seen[code] = true
		codes = append(codes, code)
		reasons = append(reasons, clipRunes(strings.TrimSpace(t.Reason), classReasonLimit))
		if len(codes) == classMaxSuggest {
			break
		}
	}
	return codes, reasons, len(codes) > 0
}

// keywordReason says, in the learner's language, which words of the note led here.
func keywordReason(lang string, terms []string) string {
	if len(terms) > 4 {
		terms = terms[:4]
	}
	list := strings.Join(terms, ", ")
	if lang == "en" {
		return clipRunes("Your notes mention: "+list, classReasonLimit)
	}
	return clipRunes("В ваших заметках встречается: "+list, classReasonLimit)
}

// topicStatuses maps topic code to notStarted | inProgress | done from the
// learner's position in the curriculum; empty on failure (callers default).
func (s *Server) topicStatuses(userID int64) map[string]string {
	states, _, err := s.computeCurriculum(userID)
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(states))
	for _, st := range states {
		switch {
		case st.Phase() == drill.Mastered || st.Phase() == drill.Interleaved:
			out[st.Topic.Code] = "done"
		case st.Progress.Attempts > 0:
			out[st.Topic.Code] = "inProgress"
		default:
			out[st.Topic.Code] = "notStarted"
		}
	}
	return out
}

func (s *Server) handleClassSuggest(c fiber.Ctx) error {
	u, cl, err := s.ownedClass(c)
	if err != nil {
		return err
	}
	var req ClassSuggestRequest
	if len(c.Body()) > 0 {
		if err := decode(c, &req); err != nil {
			return err
		}
	}
	notes := strings.TrimSpace(cl.Notes)
	if utf8.RuneCountInString(notes) < classMinNotes {
		return classBad("errors.classesNoNotes")
	}
	if err := s.requireCurriculum(); err != nil {
		return err
	}
	lang := s.answerLang(req.Lang)
	topics := s.dag.Topics()
	title := func(t curriculum.Topic) string {
		if lang == "en" {
			return t.TitleEN
		}
		return t.TitleRU
	}

	var codes, reasons []string
	source, model := "keywords", ""
	if client, cerr := llm.New(s.service("llm"), s.llmKey()); cerr == nil {
		var list strings.Builder
		for _, t := range topics {
			fmt.Fprintf(&list, "%s — %s\n", t.Code, title(t))
		}
		langName := map[string]string{"ru": "Russian", "en": "English"}[lang]
		user := "Reasons language: " + langName + "\n\nTopics:\n" + list.String() + "\nLearner's notes:\n" + notes
		ctx, cancel := context.WithTimeout(c.Context(), 60*time.Second)
		answer, aerr := client.Chat(ctx, classSuggestSystem, user, classLLMTokens)
		cancel()
		if aerr == nil {
			if cs, rs, ok := parseClassLLM(answer, func(code string) bool { _, ok := s.dag.Topic(code); return ok }); ok {
				codes, reasons = cs, rs
				source, model = "model", clipRunes(client.Model(), writingModelLimit)
			}
		}
	} else if !errors.Is(cerr, llm.ErrOff) && !errors.Is(cerr, llm.ErrNoModel) {
		// A broken endpoint is the learner's setting, not a reason to fail: the
		// keyword ranking answers, labelled as such.
		slog.WarnContext(c.Context(), "class suggest: llm client unavailable, using keywords", "error", cerr)
	}
	if source == "keywords" {
		for _, m := range curriculum.RankTopics(notes, topics, classMaxSuggest) {
			codes = append(codes, m.Code)
			reasons = append(reasons, keywordReason(lang, m.Terms))
		}
	}

	statuses := s.topicStatuses(u.ID)
	now := time.Now().UTC()
	out := SuggestionsDTO{Source: source, Model: model, GeneratedAt: now.Format(time.RFC3339), Items: []SuggestionItemDTO{}}
	for i, code := range codes {
		t, _ := s.dag.Topic(code)
		status := statuses[code]
		if status == "" {
			status = "notStarted"
		}
		reason := reasons[i]
		out.Items = append(out.Items, SuggestionItemDTO{Code: code, Title: title(t), Reason: reason, Status: status})
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	if _, err := s.db.SetClassSuggestions(u.ID, cl.ID, string(raw), model, source, now); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return classErr(fiber.StatusNotFound, "errors.classesNotFound")
		}
		return err
	}
	return c.JSON(out)
}
