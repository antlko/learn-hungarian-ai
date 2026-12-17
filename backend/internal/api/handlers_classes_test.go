package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// «Занятия» (ADR-104): CRUD, validation, isolation, suggestions, and the promise
// that none of it mints a card or writes a streak.

func newClass(t *testing.T, c *client, date string) ClassSessionDTO {
	t.Helper()
	var cl ClassSessionDTO
	resp := c.json(http.MethodPost, "/api/classes",
		ClassCreateRequest{Date: date, StartTime: "18:30", PlannedMin: 60}, &cl)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	return cl
}

func errKey(c *client, method, path string, body any) (int, string) {
	var e map[string]string
	resp := c.json(method, path, body, &e)
	return resp.StatusCode, e["error"]
}

func TestClassesCRUDTotalsAndIsolation(t *testing.T) {
	t.Parallel()
	srv, c := newPackedServer(t)
	addUser(t, c, "bela@example.com", goodPassword, "learner")
	other := signIn(t, srv, "bela@example.com", goodPassword)

	a := newClass(t, c, "2026-12-20")
	if a.Kind != "individual" || a.Status != "planned" || a.ActualMin != nil || a.EffectiveMin != 60 || a.Suggestions != nil {
		t.Fatalf("created = %+v", a)
	}
	var b ClassSessionDTO
	c.json(http.MethodPost, "/api/classes", ClassCreateRequest{Title: " Группа ", Kind: "group", Date: "2026-12-20", StartTime: "09:00", PlannedMin: 90}, &b)
	skipped := newClass(t, c, "2026-12-21")
	c.json(http.MethodPatch, fmt.Sprintf("/api/classes/%d", skipped.ID), ClassPatchRequest{Status: ptr("skipped")}, nil)

	// held: actual overrides planned; clearing returns to planned.
	var held ClassSessionDTO
	c.json(http.MethodPatch, fmt.Sprintf("/api/classes/%d", a.ID), ClassPatchRequest{Status: ptr("held"), ActualMin: ptr(120)}, &held)
	if held.Status != "held" || held.EffectiveMin != 120 || *held.ActualMin != 120 {
		t.Fatalf("held = %+v", held)
	}
	var list ClassListResponse
	c.json(http.MethodGet, "/api/classes?from=2026-12-01&to=2026-12-31", nil, &list)
	if len(list.Items) != 3 || list.Items[0].ID != b.ID || list.Items[1].ID != a.ID {
		t.Fatalf("order (date, startTime, id) wrong: %+v", list.Items)
	}
	if b.Title != "Группа" {
		t.Errorf("title not trimmed: %q", b.Title)
	}
	want := ClassTotalsDTO{Count: 3, HeldCount: 1, PlannedMin: 60 + 90, HeldMin: 120}
	if list.Totals != want {
		t.Errorf("totals = %+v, want %+v", list.Totals, want)
	}
	var cleared ClassSessionDTO
	c.json(http.MethodPatch, fmt.Sprintf("/api/classes/%d", a.ID), ClassPatchRequest{ClearActualMin: true}, &cleared)
	if cleared.ActualMin != nil || cleared.EffectiveMin != 60 {
		t.Errorf("cleared = %+v", cleared)
	}

	// Another learner sees nothing and cannot touch it.
	path := fmt.Sprintf("/api/classes/%d", a.ID)
	for _, m := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		if code, key := errKey(other, m, path, ClassPatchRequest{Notes: ptr("x")}); code != http.StatusNotFound || key != "errors.classesNotFound" {
			t.Errorf("%s as other: %d %q", m, code, key)
		}
	}
	if code, _ := errKey(other, http.MethodPost, path+"/suggest", nil); code != http.StatusNotFound {
		t.Errorf("suggest as other: %d", code)
	}
	var otherList ClassListResponse
	other.json(http.MethodGet, "/api/classes?from=2026-12-01&to=2026-12-31", nil, &otherList)
	if len(otherList.Items) != 0 {
		t.Errorf("other sees %d classes", len(otherList.Items))
	}
	if code, _ := errKey(c, http.MethodGet, "/api/classes/abc", nil); code != http.StatusNotFound {
		t.Errorf("bad id: %d", code)
	}

	if resp, _ := c.do(http.MethodDelete, path, nil); resp.StatusCode != http.StatusNoContent {
		t.Errorf("delete: %d", resp.StatusCode)
	}
	if code, _ := errKey(c, http.MethodGet, path, nil); code != http.StatusNotFound {
		t.Errorf("after delete: %d", code)
	}
}

func TestClassesValidation(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	ok := ClassCreateRequest{Date: "2026-12-20", StartTime: "18:30", PlannedMin: 60}
	with := func(f func(*ClassCreateRequest)) ClassCreateRequest { r := ok; f(&r); return r }
	create := []struct {
		name string
		req  ClassCreateRequest
		key  string
	}{
		{"feb 30", with(func(r *ClassCreateRequest) { r.Date = "2026-02-30" }), "errors.classesBadDate"},
		{"unpadded date", with(func(r *ClassCreateRequest) { r.Date = "2026-2-3" }), "errors.classesBadDate"},
		{"empty date", with(func(r *ClassCreateRequest) { r.Date = "" }), "errors.classesBadDate"},
		{"hour 24", with(func(r *ClassCreateRequest) { r.StartTime = "24:00" }), "errors.classesBadTime"},
		{"minute 60", with(func(r *ClassCreateRequest) { r.StartTime = "12:60" }), "errors.classesBadTime"},
		{"unpadded time", with(func(r *ClassCreateRequest) { r.StartTime = "9:00" }), "errors.classesBadTime"},
		{"planned 4", with(func(r *ClassCreateRequest) { r.PlannedMin = 4 }), "errors.classesBadPlanned"},
		{"planned 601", with(func(r *ClassCreateRequest) { r.PlannedMin = 601 }), "errors.classesBadPlanned"},
		{"planned 0", with(func(r *ClassCreateRequest) { r.PlannedMin = 0 }), "errors.classesBadPlanned"},
		{"kind", with(func(r *ClassCreateRequest) { r.Kind = "solo" }), "errors.classesBadKind"},
		{"title 121", with(func(r *ClassCreateRequest) { r.Title = strings.Repeat("я", 121) }), "errors.classesTitleTooLong"},
		{"notes 8001", with(func(r *ClassCreateRequest) { r.Notes = strings.Repeat("я", 8001) }), "errors.classesNotesTooLong"},
	}
	for _, tc := range create {
		if code, key := errKey(c, http.MethodPost, "/api/classes", tc.req); code != http.StatusBadRequest || key != tc.key {
			t.Errorf("%s: %d %q, want 400 %q", tc.name, code, key, tc.key)
		}
	}
	// Boundaries accepted (runes, not bytes).
	for _, r := range []ClassCreateRequest{
		with(func(r *ClassCreateRequest) { r.PlannedMin = 5; r.StartTime = "00:00" }),
		with(func(r *ClassCreateRequest) { r.PlannedMin = 600; r.StartTime = "23:59"; r.Date = "2028-02-29" }),
		with(func(r *ClassCreateRequest) { r.Title = strings.Repeat("я", 120); r.Notes = strings.Repeat("я", 8000) }),
	} {
		if resp := c.json(http.MethodPost, "/api/classes", r, nil); resp.StatusCode != http.StatusCreated {
			t.Errorf("boundary %+v: %d", r, resp.StatusCode)
		}
	}

	cl := newClass(t, c, "2026-12-20")
	p := fmt.Sprintf("/api/classes/%d", cl.ID)
	patch := []struct {
		name string
		req  ClassPatchRequest
		key  string
	}{
		{"actual 601", ClassPatchRequest{ActualMin: ptr(601)}, "errors.classesBadActual"},
		{"actual -1", ClassPatchRequest{ActualMin: ptr(-1)}, "errors.classesBadActual"},
		{"both", ClassPatchRequest{ActualMin: ptr(30), ClearActualMin: true}, "errors.classesActualConflict"},
		{"status", ClassPatchRequest{Status: ptr("done")}, "errors.classesBadStatus"},
		{"date", ClassPatchRequest{Date: ptr("2026-13-01")}, "errors.classesBadDate"},
		{"time", ClassPatchRequest{StartTime: ptr("7pm")}, "errors.classesBadTime"},
		{"planned", ClassPatchRequest{PlannedMin: ptr(1)}, "errors.classesBadPlanned"},
		{"kind", ClassPatchRequest{Kind: ptr("")}, "errors.classesBadKind"},
	}
	for _, tc := range patch {
		if code, key := errKey(c, http.MethodPatch, p, tc.req); code != http.StatusBadRequest || key != tc.key {
			t.Errorf("patch %s: %d %q, want 400 %q", tc.name, code, key, tc.key)
		}
	}
	if resp := c.json(http.MethodPatch, p, ClassPatchRequest{ActualMin: ptr(0)}, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("actual 0 must be accepted: %d", resp.StatusCode)
	}

	// Range query.
	for _, q := range []string{
		"", "?from=2026-12-01", "?from=2026-12-02&to=2026-12-01", "?from=2026-01-01&to=2027-02-05", "?from=x&to=y",
	} {
		if code, key := errKey(c, http.MethodGet, "/api/classes"+q, nil); code != http.StatusBadRequest || !strings.HasPrefix(key, "errors.classesBad") {
			t.Errorf("range %q: %d %q", q, code, key)
		}
	}
	if resp := c.json(http.MethodGet, "/api/classes?from=2026-01-01&to=2027-02-04", nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("400-day range: %d", resp.StatusCode)
	}
}

func TestClassesSuggest(t *testing.T) {
	t.Parallel()
	srv, c := newPackedServer(t)
	cl := newClass(t, c, "2026-12-20")
	p := fmt.Sprintf("/api/classes/%d", cl.ID)

	// Blank or too short a note: 400.
	if code, key := errKey(c, http.MethodPost, p+"/suggest", nil); code != http.StatusBadRequest || key != "errors.classesNoNotes" {
		t.Errorf("no notes: %d %q", code, key)
	}
	c.json(http.MethodPatch, p, ClassPatchRequest{Notes: ptr("короткая")}, nil)
	if code, key := errKey(c, http.MethodPost, p+"/suggest", nil); code != http.StatusBadRequest || key != "errors.classesNoNotes" {
		t.Errorf("short note: %d %q", code, key)
	}

	// No LLM: keywords.
	c.json(http.MethodPatch, p, ClassPatchRequest{Notes: ptr("Сегодня учили суффиксы места: -ban, -ben, -ba, -be, где, куда, откуда")}, nil)
	var sg SuggestionsDTO
	if resp := c.json(http.MethodPost, p+"/suggest", ClassSuggestRequest{Lang: "ru"}, &sg); resp.StatusCode != http.StatusOK {
		t.Fatalf("suggest: %d", resp.StatusCode)
	}
	if sg.Source != "keywords" || sg.Model != "" || sg.GeneratedAt == "" || len(sg.Items) == 0 || len(sg.Items) > 5 {
		t.Fatalf("keywords = %+v", sg)
	}
	checkItems(t, srv, sg)
	if sg.Items[0].Code != "locative-grid" {
		t.Errorf("first = %q, want locative-grid", sg.Items[0].Code)
	}
	var got ClassSessionDTO
	c.json(http.MethodGet, p, nil, &got)
	if got.Suggestions == nil || got.Suggestions.Source != "keywords" || len(got.Suggestions.Items) != len(sg.Items) {
		t.Errorf("not stored on the row: %+v", got.Suggestions)
	}

	// English asks for English titles and reasons.
	var en SuggestionsDTO
	c.json(http.MethodPost, p+"/suggest", ClassSuggestRequest{Lang: "en"}, &en)
	if len(en.Items) == 0 || !strings.HasPrefix(en.Items[0].Reason, "Your notes mention") {
		t.Errorf("en = %+v", en)
	}

	// A note that matches nothing: an honest empty list, source keywords.
	c.json(http.MethodPatch, p, ClassPatchRequest{Notes: ptr("qzxvwjkl zzzz qqqq xxxxx")}, nil)
	var none SuggestionsDTO
	if resp := c.json(http.MethodPost, p+"/suggest", nil, &none); resp.StatusCode != http.StatusOK || len(none.Items) != 0 || none.Source != "keywords" {
		t.Errorf("no match: %d %+v", resp.StatusCode, none)
	}

	// Stub model: valid JSON with a fence, an unknown code, a duplicate.
	c.json(http.MethodPatch, p, ClassPatchRequest{Notes: ptr("Мы повторяли винительный падеж и olvastam könyvet")}, nil)
	good := "Конечно!\n```json\n{\"topics\":[{\"code\":\"accusative\",\"reason\":\"Вы учили винительный падеж\"}," +
		"{\"code\":\"nonsense\",\"reason\":\"x\"},{\"code\":\"accusative\",\"reason\":\"dup\"}," +
		"{\"code\":\"definite-conjugation\",\"reason\":\"" + strings.Repeat("я", 300) + "\"}]}\n```"
	fake, _ := fakeLLM(t, good)
	enableLLM(t, srv, fake.URL)
	var m SuggestionsDTO
	if resp := c.json(http.MethodPost, p+"/suggest", ClassSuggestRequest{Lang: "ru"}, &m); resp.StatusCode != http.StatusOK {
		t.Fatalf("model suggest: %d", resp.StatusCode)
	}
	if m.Source != "model" || m.Model != "test-model" || len(m.Items) != 2 || m.Items[0].Code != "accusative" || m.Items[1].Code != "definite-conjugation" {
		t.Fatalf("model = %+v", m)
	}
	if n := len([]rune(m.Items[1].Reason)); n > 160 {
		t.Errorf("reason not clipped: %d runes", n)
	}
	checkItems(t, srv, m)

	// An unreachable endpoint is not an error either: keywords answer, and the
	// row's updated_at moves with the stored suggestion.
	var before ClassSessionDTO
	c.json(http.MethodGet, p, nil, &before)
	time.Sleep(5 * time.Millisecond)
	enableLLM(t, srv, "http://127.0.0.1:1")
	var dead SuggestionsDTO
	if resp := c.json(http.MethodPost, p+"/suggest", nil, &dead); resp.StatusCode != http.StatusOK || dead.Source != "keywords" {
		t.Errorf("dead endpoint: %d %+v", resp.StatusCode, dead)
	}
	var after ClassSessionDTO
	c.json(http.MethodGet, p, nil, &after)
	if after.UpdatedAt <= before.UpdatedAt {
		t.Errorf("updatedAt not bumped: %s -> %s", before.UpdatedAt, after.UpdatedAt)
	}

	// Junk and all-unknown answers fall back to keywords.
	for _, junk := range []string{"не знаю", `{"topics":[{"code":"zzz","reason":"x"}]}`, `{"topics":"nope"}`} {
		fake, _ := fakeLLM(t, junk)
		enableLLM(t, srv, fake.URL)
		var f SuggestionsDTO
		if resp := c.json(http.MethodPost, p+"/suggest", nil, &f); resp.StatusCode != http.StatusOK || f.Source != "keywords" || f.Model != "" {
			t.Errorf("junk %q: %d %+v", junk, resp.StatusCode, f)
		}
		checkItems(t, srv, f)
	}
}

func checkItems(t *testing.T, srv *Server, sg SuggestionsDTO) {
	t.Helper()
	seen := map[string]bool{}
	for _, it := range sg.Items {
		if _, ok := srv.dag.Topic(it.Code); !ok || seen[it.Code] {
			t.Errorf("invalid or duplicate code %q", it.Code)
		}
		seen[it.Code] = true
		if it.Title == "" || it.Reason == "" || len([]rune(it.Reason)) > 160 {
			t.Errorf("item = %+v", it)
		}
		switch it.Status {
		case "notStarted", "inProgress", "done":
		default:
			t.Errorf("status %q", it.Status)
		}
	}
}

func TestParseClassLLM(t *testing.T) {
	valid := func(c string) bool { return c == "a" || c == "b" || c == "c" || c == "d" || c == "e" || c == "f" }
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{`{"topics":[{"code":"a","reason":"r"},{"code":"a","reason":"r"},{"code":"zz","reason":"r"}]}`, []string{"a"}},
		{`prose {"topics":[{"code":" b "}]} trailing`, []string{"b"}},
		{`{"topics":[{"code":"a"},{"code":"b"},{"code":"c"},{"code":"d"},{"code":"e"},{"code":"f"}]}`, []string{"a", "b", "c", "d", "e"}},
		{`{"topics":[]}`, nil},
		{`nothing`, nil},
		{`{`, nil},
		{`{"topics":[{"code":7}]}`, nil},
	} {
		codes, _, ok := parseClassLLM(tc.in, valid)
		if ok != (len(tc.want) > 0) || strings.Join(codes, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%q -> %v %v, want %v", tc.in, codes, ok, tc.want)
		}
	}
}

// The class diary mints nothing: no card, note, gloss, schedule, streak or
// writing/tutor row appears around any route, with the model on or off.
func TestClassesMintNothing(t *testing.T) {
	t.Parallel()
	srv, c := newPackedServer(t)
	tables := []string{"note", "card", "user_gloss", "lemma_state", "morph_state", "review_log",
		"feature_review", "practice_log", "daily_log", "topic_progress", "drill_attempt", "note_origin",
		"tutor_thread", "tutor_message", "writing_piece", "writing_check", "listen_log"}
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
	run := func() {
		cl := newClass(t, c, "2026-12-20")
		p := fmt.Sprintf("/api/classes/%d", cl.ID)
		c.do(http.MethodPatch, p, ClassPatchRequest{Status: ptr("held"), ActualMin: ptr(90),
			Notes: ptr("Прошедшее время: találkoztunk, olvastam, винительный падеж")})
		c.do(http.MethodPost, p+"/suggest", ClassSuggestRequest{Lang: "ru"})
		c.do(http.MethodGet, p, nil)
		c.do(http.MethodGet, "/api/classes?from=2026-12-01&to=2026-12-31", nil)
		c.do(http.MethodDelete, p, nil)
	}
	run()
	fake, _ := fakeLLM(t, `{"topics":[{"code":"accusative","reason":"x"}]}`)
	enableLLM(t, srv, fake.URL)
	run()
	after := count()
	for _, tb := range tables {
		if before[tb] != after[tb] {
			t.Errorf("%s: %d rows before, %d after — classes must mint nothing", tb, before[tb], after[tb])
		}
	}
}

func ptr[T any](v T) *T { return &v }
