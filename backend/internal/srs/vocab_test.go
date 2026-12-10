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
	if got := breakdownFor(bds, ScopeAll).DueNow; got != 0 {
		t.Errorf("a word card leaked into all: %d", got)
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
