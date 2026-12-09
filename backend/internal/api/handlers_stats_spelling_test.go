package api

import (
	"net/http"
	"testing"
)

// The spelling list shows words whose LATEST typed answer was an accent pass,
// with the full spelling from the note, and drops a word once it is typed
// right (ADR-094). Display-only: it writes nothing.
func TestStatsSpellingListsAccentPassesUntilTypedRight(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)

	var empty SpellingResponse
	if resp := c.json(http.MethodGet, "/api/stats/spelling", nil, &empty); resp.StatusCode != 200 {
		t.Fatalf("spelling: %d", resp.StatusCode)
	}
	if empty.Total != 0 || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty state must be a bare empty array, got %+v", empty)
	}

	var created CreateNoteResponse
	c.json(http.MethodPost, "/api/notes", map[string]any{
		"hu": "A házban van a könyv.", "targetForm": "házban", "glossEn": "in the house",
	}, &created)
	cardID := productiveCardID(t, c, created.NoteID)
	answer := func(typed string) {
		t.Helper()
		var res AnswerResponse
		c.json(http.MethodPost, "/api/review/answer", map[string]any{
			"cardId": cardID, "typed": typed, "durationMs": 2000}, &res)
	}

	answer("hazban")
	var got SpellingResponse
	c.json(http.MethodGet, "/api/stats/spelling", nil, &got)
	if got.Total != 1 || len(got.Items) != 1 {
		t.Fatalf("want one word on the list, got %+v", got)
	}
	it := got.Items[0]
	if it.NoteID != created.NoteID || it.Typed != "hazban" || it.Correct != "házban" || it.Kind != "length" {
		t.Errorf("unexpected item %+v", it)
	}

	answer("házban") // typed with the marks: the word leaves the list by itself
	c.json(http.MethodGet, "/api/stats/spelling", nil, &got)
	if got.Total != 0 {
		t.Errorf("a word typed right must drop off the list, got %+v", got)
	}
}
