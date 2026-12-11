package srs

import (
	"testing"
	"time"
)

// Words Breakdowns must equal what is served when cards are DUE, not only new,
// and ActionableDue (the streak) counts a due word card (ADR-095).
func TestWordsPileDueParityAndActionableDue(t *testing.T) {
	e, uid := newEngine(t)
	s := e.store
	now := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)

	id, err := s.CreateVocab(uid, 7, "ház", "дом", "house", now)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := s.LemmaStatus(uid, 7); st != "learning" {
		t.Errorf("lemma status = %q, want learning", st)
	}
	var cardIDs []int64
	rows, err := s.db.Query(`SELECT id FROM card WHERE note_id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c int64
		_ = rows.Scan(&c)
		cardIDs = append(cardIDs, c)
	}
	rows.Close()
	for _, c := range cardIDs {
		forceCard(t, s, c, 2, now.Add(-time.Hour), now.Add(-24*time.Hour))
	}

	items, counts, err := s.Queue(uid, ScopeWords, 0, 0, true, now)
	if err != nil {
		t.Fatal(err)
	}
	bds, err := s.Breakdowns(uid, true, now)
	if err != nil {
		t.Fatal(err)
	}
	w := breakdownFor(bds, ScopeWords)
	if w.DueNow != len(items) || counts.Due != w.DueNow || w.DueNow != 1 {
		t.Errorf("words dueNow=%d served=%d counts.due=%d, want 1 each", w.DueNow, len(items), counts.Due)
	}
	if w.BuriedToday != 1 {
		t.Errorf("buried = %d, want the sibling direction", w.BuriedToday)
	}
	if got := breakdownFor(bds, ScopeAll).DueNow; got != 1 {
		t.Errorf("all dueNow = %d, want 1: a due word card is ordinary review (ADR-098)", got)
	}
	allItems, allCounts, err := s.Queue(uid, ScopeAll, 0, 0, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(allItems) != 1 || allItems[0].Kind != "vocab" || allCounts.Due != 1 {
		t.Errorf("all queue = %d items, counts.due %d; want the one due word card", len(allItems), allCounts.Due)
	}
	n, err := s.ActionableDue(uid, true, now)
	if err != nil || n != 1 {
		t.Errorf("ActionableDue = %d, %v; want 1 (a due word card counts)", n, err)
	}

	// Trashing the note takes it out of the words queue.
	if _, err := s.Trash(uid, id, now); err != nil {
		t.Fatal(err)
	}
	items, _, _ = s.Queue(uid, ScopeWords, 0, 0, true, now)
	if len(items) != 0 {
		t.Errorf("a trashed word card is still served: %d", len(items))
	}
}

// The daily new-card budget is ONE budget: a word card and a sentence card draw
// from the same pool under `all`, never from two (ADR-016, ADR-098).
func TestWordCardsShareTheGlobalNewBudget(t *testing.T) {
	e, uid := newEngine(t)
	s := e.store
	now := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)

	scopedNote(t, s, uid, "manual", "a", now)
	if _, err := s.CreateVocab(uid, 7, "ház", "дом", "house", now); err != nil {
		t.Fatal(err)
	}
	// Two cards in total are new on each side (recognize + produce for the
	// word); a budget of 1 must serve exactly one new card across both.
	items, _, err := s.Queue(uid, ScopeAll, 1, 0, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Errorf("a budget of 1 served %d new cards under all, want 1", len(items))
	}
	big, _, err := s.Queue(uid, ScopeAll, 100, 0, true, now)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, it := range big {
		kinds[it.Kind] = true
	}
	if !kinds["vocab"] || !kinds["sentence"] {
		t.Errorf("all should serve both sentence and word cards, got %v", kinds)
	}
}

// Practice deals only words the learner has already met, and `unit:<code>`
// selects one course unit's words.
func TestPracticeOnlyMetCardsAndUnitScope(t *testing.T) {
	e, uid := newEngine(t)
	s := e.store
	now := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)

	met := wordNote(t, s, uid, 1, "ház", "course:m1-u1", now)
	wordNote(t, s, uid, 2, "víz", "course:m1-u1", now) // never shown: stays new
	wordNote(t, s, uid, 3, "kenyér", "course:m1-u2", now)
	var c int64
	if err := s.db.QueryRow(`SELECT id FROM card WHERE note_id = ? LIMIT 1`, met).Scan(&c); err != nil {
		t.Fatal(err)
	}
	forceCard(t, s, c, 2, now.Add(24*time.Hour), now.Add(-time.Hour))

	items, err := s.PracticeQueue(uid, ScopeAll, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].CardID != c {
		t.Errorf("practice dealt %d cards, want only the one met card", len(items))
	}
	if n, _ := s.PracticeCount(uid, ScopeAll); n != 1 {
		t.Errorf("pool = %d, want 1", n)
	}

	sc, ok := ParseScope("unit:m1-u1")
	if !ok || !sc.IsUnit() {
		t.Fatal("unit:m1-u1 must parse")
	}
	if _, ok := ParseScope("unit:x'; DROP"); ok {
		t.Error("a malformed unit code must be refused")
	}
	if items, _ := s.PracticeQueue(uid, sc, 20); len(items) != 1 {
		t.Errorf("unit scope dealt %d, want 1", len(items))
	}
	other, _ := ParseScope("unit:m1-u2")
	if items, _ := s.PracticeQueue(uid, other, 20); len(items) != 0 {
		t.Errorf("another unit dealt %d, want 0 (nothing met there)", len(items))
	}
	if bd, _ := s.Breakdowns(uid, true, now, sc); breakdownFor(bd, sc).NewNotes != 1 {
		t.Errorf("unit breakdown new notes = %d, want 1", breakdownFor(bd, sc).NewNotes)
	}
}
