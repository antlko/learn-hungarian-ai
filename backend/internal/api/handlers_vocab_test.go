package api

import (
	"net/http"
	"testing"

	"tanulom/internal/srs"
)

// Plain-word cards (ADR-095): a separate pile that never leaks into the
// sentence numbers, grades the dictionary form, and writes no feature state.
func TestVocabWordsPile(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	noteOn(t, c, map[string]any{"hu": "A házban van a könyv.", "targetForm": "házban"})

	var st VocabStatusResponse
	c.json(http.MethodGet, "/api/review/words", nil, &st)
	if st.Eligible != 1 {
		t.Fatalf("eligible = %d, want 1", st.Eligible)
	}
	var added AddVocabResponse
	if resp := c.json(http.MethodPost, "/api/review/words", map[string]any{}, &added); resp.StatusCode != 200 || added.Added != 1 {
		t.Fatalf("bulk add: %d %+v", resp.StatusCode, added)
	}
	// Idempotent: nothing left to add.
	c.json(http.MethodPost, "/api/review/words", map[string]any{}, &added)
	if added.Added != 0 {
		t.Errorf("second bulk add created %d notes", added.Added)
	}

	var words, all QueueResponse
	c.json(http.MethodGet, "/api/review/queue?scope=words", nil, &words)
	c.json(http.MethodGet, "/api/review/queue", nil, &all)
	if len(words.Items) == 0 {
		t.Fatal("words pile is empty")
	}
	for _, it := range words.Items {
		if it.Kind != "vocab" || it.Direction == srs.Cloze || it.Target != nil {
			t.Errorf("unexpected words item %+v", it)
		}
		if it.Direction == srs.Produce && it.Expected != "ház" {
			t.Errorf("produce expects %q, want the dictionary form", it.Expected)
		}
	}
	var allVocab int
	for _, it := range all.Items {
		if it.Kind == "vocab" {
			allVocab++
		}
	}
	if allVocab == 0 {
		t.Error("the default (all) queue omits word cards (ADR-098)")
	}
	// Breakdown parity: the words tile equals what is served.
	by := map[srs.Scope]srs.Breakdown{}
	for _, b := range words.Scopes {
		by[b.Scope] = b
	}
	if by[srs.ScopeWords].NewNotes != 1 || by[srs.ScopeWords].NewCards != 2 {
		t.Errorf("words breakdown %+v", by[srs.ScopeWords])
	}
	if got, want := by[srs.ScopeAll].NewCards, by[srs.ScopeCourse].NewCards+by[srs.ScopeReader].NewCards+by[srs.ScopeWords].NewCards; got != want {
		t.Errorf("all = %d, course+reader+words = %d", got, want)
	}

	// A typed answer is a real review; undo takes it back.
	var card srs.QueueItem
	for _, it := range words.Items {
		card = it
	}
	var res AnswerResponse
	body := map[string]any{"cardId": card.CardID, "rating": 3}
	if card.Direction == srs.Produce {
		body = map[string]any{"cardId": card.CardID, "typed": "ház"}
	}
	if resp := c.json(http.MethodPost, "/api/review/answer", body, &res); resp.StatusCode != 200 {
		t.Fatalf("answer: %d", resp.StatusCode)
	}
	if len(res.GradedFeatures) != 0 {
		t.Errorf("a plain word graded features: %+v", res.GradedFeatures)
	}
	if resp, _ := c.do(http.MethodPost, "/api/review/undo", nil); resp.StatusCode != 200 {
		t.Errorf("undo: %d", resp.StatusCode)
	}
}

// «Знаю» is never overridden by a card.
func TestVocabRefusesAKnownWord(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	created := noteOn(t, c, map[string]any{"hu": "A házban van a könyv.", "targetForm": "házban"})
	if resp, _ := c.do(http.MethodPost, "/api/notes/"+itoa(created.NoteID)+"/know", nil); resp.StatusCode != 200 {
		t.Fatalf("know: %d", resp.StatusCode)
	}
	var st VocabStatusResponse
	c.json(http.MethodGet, "/api/review/words", nil, &st)
	if st.Eligible != 0 {
		t.Errorf("a known word is eligible: %d", st.Eligible)
	}
}

func addWordCards(t *testing.T, c *client) {
	t.Helper()
	noteOn(t, c, map[string]any{"hu": "A házban van a könyv.", "targetForm": "házban"})
	var added AddVocabResponse
	if resp := c.json(http.MethodPost, "/api/review/words", map[string]any{}, &added); resp.StatusCode != 200 || added.Added != 1 {
		t.Fatalf("bulk add: %d %+v", resp.StatusCode, added)
	}
}

// Undo puts the word card back exactly where it was.
func TestVocabUndoRestoresTheCard(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	addWordCards(t, c)
	var before QueueResponse
	c.json(http.MethodGet, "/api/review/queue?scope=words", nil, &before)
	card := before.Items[0]

	if resp := c.json(http.MethodPost, "/api/review/answer", map[string]any{"cardId": card.CardID, "rating": 3}, nil); resp.StatusCode != 200 {
		t.Fatalf("answer: %d", resp.StatusCode)
	}
	if resp, _ := c.do(http.MethodPost, "/api/review/undo", nil); resp.StatusCode != 200 {
		t.Fatalf("undo: %d", resp.StatusCode)
	}
	var after QueueResponse
	c.json(http.MethodGet, "/api/review/queue?scope=words", nil, &after)
	if len(after.Items) == 0 || after.Items[0].CardID != card.CardID || !after.Items[0].IsNew || after.Items[0].State != 0 {
		t.Errorf("after undo %+v, want the same new card %+v", after.Items, card)
	}
}

// A trashed word card, or a word marked «Знаю», leaves the words queue.
func TestVocabTrashAndKnowRemoveItFromTheQueue(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"trash", "know"} {
		_, c := newPackedServer(t)
		addWordCards(t, c)
		var q QueueResponse
		c.json(http.MethodGet, "/api/review/queue?scope=words", nil, &q)
		if resp, _ := c.do(http.MethodPost, "/api/notes/"+itoa(q.Items[0].NoteID)+"/"+action, nil); resp.StatusCode != 200 {
			t.Fatalf("%s: %d", action, resp.StatusCode)
		}
		c.json(http.MethodGet, "/api/review/queue?scope=words", nil, &q)
		if len(q.Items) != 0 {
			t.Errorf("%s: %d word cards still served", action, len(q.Items))
		}
	}
}

func TestAddVocabStatuses(t *testing.T) {
	t.Parallel()
	s, c := newPackedServer(t)
	anon := &client{t: t, app: s}
	if resp, _ := anon.do(http.MethodPost, "/api/review/words", map[string]any{"lemmaId": 1}); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d, want 401", resp.StatusCode)
	}
	if resp, _ := c.do(http.MethodPost, "/api/review/words", map[string]any{"lemmaId": 999999}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("no pack meaning: %d, want 404", resp.StatusCode)
	}
	created := noteOn(t, c, map[string]any{"hu": "A házban van a könyv.", "targetForm": "házban"})
	var q QueueResponse
	c.json(http.MethodGet, "/api/review/queue", nil, &q)
	var lemma int64
	for _, it := range q.Items {
		if it.NoteID == created.NoteID && it.LemmaID != nil {
			lemma = *it.LemmaID
		}
	}
	if lemma == 0 {
		t.Fatal("no lemma id on the sentence card")
	}
	if resp, _ := c.do(http.MethodPost, "/api/notes/"+itoa(created.NoteID)+"/know", nil); resp.StatusCode != 200 {
		t.Fatalf("know: %d", resp.StatusCode)
	}
	if resp, _ := c.do(http.MethodPost, "/api/review/words", map[string]any{"lemmaId": lemma}); resp.StatusCode != http.StatusConflict {
		t.Errorf("known word: %d, want 409", resp.StatusCode)
	}
}

// Trash is practised, never scheduled — words included.
func TestQueueWordsScopeStillRefusesTrash(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	if resp, _ := c.do(http.MethodGet, "/api/review/queue?scope=trash", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("scope=trash: %d, want 400", resp.StatusCode)
	}
	if resp, _ := c.do(http.MethodGet, "/api/review/queue?scope=words", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("scope=words: %d, want 200", resp.StatusCode)
	}
}
