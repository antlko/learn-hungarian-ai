package srs

import (
	"testing"
	"time"
)

// ADR-101: the daily new budget counts WORDS. The next exercise of a word that
// was started on an earlier day is not a new word: it spends no budget, comes
// after the new words, and the pool counts leave it out.
func TestNextExerciseOfStartedWordIsFreeAndLast(t *testing.T) {
	e, uid := newEngine(t)
	s := e.store
	now := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour)

	a := noteWith(t, s, uid, "a", []Direction{Recognize, Produce}, yesterday)
	if _, err := e.Answer(uid, mustCard(t, s, uid, a[0].ID),
		mustNote(t, s, uid, a[0].NoteID), Outcome{Correct: true}, "", yesterday); err != nil {
		t.Fatal(err)
	}
	// Park the answered card far away so only its sibling is in play.
	forceCard(t, s, a[0].ID, 2, now.Add(10*24*time.Hour), yesterday)
	noteWith(t, s, uid, "b", []Direction{Recognize, Produce}, now)
	noteWith(t, s, uid, "c", []Direction{Recognize, Produce}, now)

	items, counts, err := s.Queue(uid, ScopeAll, 2, 0, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if counts.IntroducedToday != 0 {
		t.Errorf("introduced today = %d, want 0: the word was started yesterday", counts.IntroducedToday)
	}
	if counts.NewShownNotes != 2 {
		t.Errorf("shown new words = %d, want 2 (the budget), started word not counted", counts.NewShownNotes)
	}
	if counts.New != 4 {
		t.Errorf("pool new cards = %d, want 4: the started word is not in the new pool", counts.New)
	}
	if len(items) != 3 {
		t.Fatalf("served %d cards, want 2 new words + 1 next exercise", len(items))
	}
	last := items[len(items)-1]
	if !last.NoteStarted || last.NoteID != a[0].NoteID {
		t.Errorf("last item = note %d started=%v, want the started word's next exercise", last.NoteID, last.NoteStarted)
	}
	for _, it := range items[:2] {
		if it.NoteStarted {
			t.Errorf("a new word was flagged as started: note %d", it.NoteID)
		}
	}
}

// Introduced today counts a word once, however many of its cards are first
// answered today, and not at all when its first answer was on an earlier day.
func TestIntroducedTodayCountsWords(t *testing.T) {
	e, uid := newEngine(t)
	s := e.store
	now := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)

	for _, target := range []string{"a", "b"} {
		cards := noteWith(t, s, uid, target, []Direction{Recognize, Produce}, now)
		for _, c := range cards {
			if _, err := e.Answer(uid, mustCard(t, s, uid, c.ID),
				mustNote(t, s, uid, c.NoteID), Outcome{Correct: true}, "", now); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := s.newCardsIntroducedToday(uid, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got != 2 {
		t.Errorf("introduced today = %d, want 2 words (4 cards answered)", got)
	}
	got, err = s.newCardsIntroducedToday(uid, now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got != 0 {
		t.Errorf("next day introduced = %d, want 0: first answers were yesterday", got)
	}
}

func TestTakeWordsCountsDistinctNotes(t *testing.T) {
	in := []QueueItem{{NoteID: 1}, {NoteID: 1}, {NoteID: 2}, {NoteID: 3}}
	if got := takeWords(in, 2); len(got) != 3 || got[2].NoteID != 2 {
		t.Errorf("takeWords = %+v, want both cards of note 1 then note 2", got)
	}
}
