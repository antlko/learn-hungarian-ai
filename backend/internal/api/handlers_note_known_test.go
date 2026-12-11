package api

import (
	"net/http"
	"testing"

	"tanulom/internal/srs"
)

// A word the learner marked «Знаю» is not given a card from a text (ADR-099),
// while an ordinary word is still added.
func TestCreateNoteRefusesAKnownLemma(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	first := noteOn(t, c, map[string]any{"hu": "A házban van a könyv.", "targetForm": "házban"})
	if resp, _ := c.do(http.MethodPost, "/api/notes/"+itoa(first.NoteID)+"/know", nil); resp.StatusCode != 200 {
		t.Fatalf("know: %d", resp.StatusCode)
	}
	var before QueueResponse
	c.json(http.MethodGet, "/api/review/queue", nil, &before)

	resp := c.json(http.MethodPost, "/api/notes", map[string]any{"hu": "Ez a ház nagy.", "targetForm": "ház"}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("add of a known word: %d, want 409", resp.StatusCode)
	}
	var after QueueResponse
	c.json(http.MethodGet, "/api/review/queue", nil, &after)
	if len(after.Items) != len(before.Items) {
		t.Errorf("queue changed %d -> %d after refused adds", len(before.Items), len(after.Items))
	}

	// A different word still works.
	noteOn(t, c, map[string]any{"hu": "Az asztalon van a könyv.", "targetForm": "asztalon"})
}

// A new card of a word the learner already answered on another note is marked
// lemmaSeen; a first-time word and a sibling direction of the same note are not.
func TestQueueLemmaSeen(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	a := noteOn(t, c, map[string]any{"hu": "A házban van a könyv.", "targetForm": "házban"})
	other := noteOn(t, c, map[string]any{"hu": "Az asztalon van a könyv.", "targetForm": "asztalon"})

	var q QueueResponse
	c.json(http.MethodGet, "/api/review/queue", nil, &q)
	var answered srs.QueueItem
	for _, it := range q.Items {
		if it.NoteID == a.NoteID && it.Direction == srs.Recognize {
			answered = it
		}
		if it.LemmaSeen {
			t.Fatalf("nothing answered yet but item %d is lemmaSeen", it.CardID)
		}
	}
	if answered.CardID == 0 {
		t.Skip("no recognize card in the default plan")
	}
	if resp := c.json(http.MethodPost, "/api/review/answer", map[string]any{"cardId": answered.CardID, "rating": 3}, nil); resp.StatusCode != 200 {
		t.Fatalf("answer: %d", resp.StatusCode)
	}

	b := noteOn(t, c, map[string]any{"hu": "Ez a ház nagy.", "targetForm": "ház"})
	c.json(http.MethodGet, "/api/review/queue", nil, &q)
	var bSeen, otherSeen, siblingSeen, bNew int
	for _, it := range q.Items {
		switch {
		case it.NoteID == b.NoteID && it.IsNew:
			bNew++
			if it.LemmaSeen {
				bSeen++
			}
		case it.NoteID == other.NoteID && it.LemmaSeen:
			otherSeen++
		case it.NoteID == a.NoteID && it.IsNew && it.LemmaSeen:
			siblingSeen++
		}
	}
	if bNew == 0 || bSeen != bNew {
		t.Errorf("new cards of the second sentence: %d, lemmaSeen %d; want all", bNew, bSeen)
	}
	if otherSeen != 0 || siblingSeen != 0 {
		t.Errorf("lemmaSeen leaked: other word %d, sibling of the answered note %d", otherSeen, siblingSeen)
	}
}
