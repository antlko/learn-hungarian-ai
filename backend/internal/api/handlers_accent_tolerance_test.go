package api

import (
	"net/http"
	"testing"

	"tanulom/internal/srs"
)

// Accent tolerance, end to end over the real handler.
//
// The scenario is the one from the field: the learner typed `viszlat` on an
// English keyboard for a card whose answer is `Viszlát`, and was failed on
// hardware. Tolerance accepts the word, rates it Good (ADR-090),
// keeps the diff so the missing mark is underlined, and says in the response
// that this was a tolerated pass. It is on by default, it can be turned off,
// and the `spell` direction never honours it — that direction exists to train
// exactly the diacritics being forgiven.
func TestAccentToleranceAcceptsAccentlessTyping(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)

	var created CreateNoteResponse
	if resp := c.json(http.MethodPost, "/api/notes", map[string]any{
		"hu": "A házban van a könyv.", "targetForm": "házban", "glossEn": "in the house",
	}, &created); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create note: %d", resp.StatusCode)
	}

	cardID := productiveCardID(t, c, created.NoteID)

	var res AnswerResponse
	c.json(http.MethodPost, "/api/review/answer", map[string]any{
		"cardId": cardID, "typed": "hazban", "durationMs": 3000,
	}, &res)

	if !res.Correct {
		t.Fatal("hazban for házban must be accepted with tolerance on (the default)")
	}
	if !res.AcceptedWithAccents {
		t.Error("a tolerated pass must say so — a silent pass is the one forbidden outcome")
	}
	if res.Rating != int(srs.Good) {
		t.Errorf("a tolerated pass is not an error and rates Good (ADR-090), got %d", res.Rating)
	}
	if res.Explain == nil || res.Explain.Reason != srs.ReasonAccentLength {
		t.Errorf("explain must carry the stored reason accent_length, got %+v", res.Explain)
	}
	if res.Diff == nil || res.Diff.Match {
		t.Error("the diff must still show the missing accent")
	}
}

func TestAccentToleranceCanBeTurnedOff(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)

	var settings SettingsDTO
	c.json(http.MethodGet, "/api/settings", nil, &settings)
	settings.Review.AccentTolerance = false
	var upd UpdateSettingsResponse
	if resp := c.json(http.MethodPut, "/api/settings",
		map[string]any{"review": settings.Review}, &upd); resp.StatusCode != 200 {
		t.Fatalf("settings: %d", resp.StatusCode)
	}
	if upd.Settings.Review.AccentTolerance {
		t.Fatal("the setting did not stick")
	}

	var created CreateNoteResponse
	c.json(http.MethodPost, "/api/notes", map[string]any{
		"hu": "A házban van a könyv.", "targetForm": "házban", "glossEn": "in the house",
	}, &created)
	cardID := productiveCardID(t, c, created.NoteID)

	var res AnswerResponse
	c.json(http.MethodPost, "/api/review/answer", map[string]any{
		"cardId": cardID, "typed": "hazban", "durationMs": 3000,
	}, &res)
	if res.Correct {
		t.Error("with tolerance off, hazban for házban is wrong — that is what off means")
	}
}

// productiveCardID finds a typed-direction card of the note, preferring one
// that is not `spell`.
//
// The direction it lands on MATTERS now: `produce` grades the dictionary form
// and `cloze` grades the surface form, so a helper that took whichever came
// first would silently swap which string these tests type against. Cloze is
// preferred explicitly, because `házban` is what they are written around; the
// alternative is that a change to a direction WEIGHT reads as a tolerance
// regression. See ADR-017.
func productiveCardID(t *testing.T, c *client, noteID int64) int64 {
	t.Helper()
	var queue QueueResponse
	c.json(http.MethodGet, "/api/review/queue", nil, &queue)
	var spellID int64
	for _, it := range queue.Items {
		if it.NoteID != noteID {
			continue
		}
		switch it.Direction {
		case srs.Cloze:
			return it.CardID
		case srs.Spell:
			spellID = it.CardID
		}
	}
	if spellID != 0 {
		t.Skip("only a spell card was planned; tolerance does not apply there")
	}
	t.Fatal("no productive card in the queue for this note")
	return 0
}

// The field bug (ADR-090): an accent-only answer accepted by tolerance used to
// rate Hard, and Hard on a Learning card does not advance the step, so the card
// sat at «шаг 1 из 2» with progress 6 and a "+0" forever. Now it rates Good and
// the step advances; a hinted answer stays Hard and repeats the step, and the
// explanation says why in both cases.
func TestAccentPassAdvancesLearningStepAndHintRepeatsIt(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)

	var created CreateNoteResponse
	if resp := c.json(http.MethodPost, "/api/notes", map[string]any{
		"hu": "A házban van a könyv.", "targetForm": "házban", "glossEn": "in the house",
	}, &created); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create note: %d", resp.StatusCode)
	}
	cardID := productiveCardID(t, c, created.NoteID)

	answer := func(body map[string]any) AnswerResponse {
		t.Helper()
		body["cardId"] = cardID
		body["durationMs"] = 3000
		var res AnswerResponse
		c.json(http.MethodPost, "/api/review/answer", body, &res)
		if res.Explain == nil {
			t.Fatal("no explain in the answer response")
		}
		return res
	}

	// A wrong answer puts the new card on the first learning step.
	first := answer(map[string]any{"typed": "zzzzzz"})
	if first.Correct || first.Explain.StepAfter != 1 || first.Explain.StepTotal != 2 {
		t.Fatalf("setup: want a wrong answer on step 1 of 2, got correct=%v %+v", first.Correct, first.Explain)
	}

	// Hint: correct but Hard -> the step repeats, and the reason says so.
	hinted := answer(map[string]any{"typed": "házban", "usedHint": true})
	e := hinted.Explain
	if hinted.Rating != int(srs.Hard) || e.Reason != srs.ReasonHint {
		t.Fatalf("hint: want Hard/hint, got rating %d reason %q", hinted.Rating, e.Reason)
	}
	if e.StepAdvanced || e.StepAfter != e.StepBefore || e.ProgressAfter != e.ProgressBefore {
		t.Errorf("hint on a learning card must repeat the step, got %+v", e)
	}

	// Accent-only: Good, reason stored, the step advances and progress rises.
	acc := answer(map[string]any{"typed": "hazban"})
	e = acc.Explain
	if acc.Rating != int(srs.Good) || e.Reason != srs.ReasonAccentLength {
		t.Fatalf("accent: want Good/accent_length, got rating %d reason %q", acc.Rating, e.Reason)
	}
	if !e.StepAdvanced || e.StepAfter <= e.StepBefore || e.ProgressAfter <= e.ProgressBefore {
		t.Errorf("accent pass must advance the step and the progress, got %+v", e)
	}
	if e.NextDue.IsZero() {
		t.Error("explain must carry the exact next due date")
	}

	// The reason is what the log stored.
	var got string
	if err := c.app.db.QueryRow(`SELECT grade_reason FROM review_log
		WHERE card_id = ? ORDER BY id DESC LIMIT 1`, cardID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "accent_length" {
		t.Errorf("review_log.grade_reason = %q, want accent_length", got)
	}
}

// ö/o is a different sound, not a longer one: the class must be named so.
func TestAccentPassNamesVowelQuality(t *testing.T) {
	t.Parallel()
	_, c := newPackedServer(t)
	var created CreateNoteResponse
	c.json(http.MethodPost, "/api/notes", map[string]any{
		"hu": "Önnel jöttem.", "targetForm": "önnel", "glossEn": "with yourself",
	}, &created)
	cardID := productiveCardID(t, c, created.NoteID)
	var res AnswerResponse
	c.json(http.MethodPost, "/api/review/answer", map[string]any{
		"cardId": cardID, "typed": "onnel", "durationMs": 3000,
	}, &res)
	if !res.Correct || res.Rating != int(srs.Good) {
		t.Fatalf("onnel for önnel: want accepted Good, got correct=%v rating=%d", res.Correct, res.Rating)
	}
	if res.Explain == nil || res.Explain.Reason != srs.ReasonAccentQuality {
		t.Errorf("want accent_quality, got %+v", res.Explain)
	}
}
