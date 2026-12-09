package api

import (
	"github.com/gofiber/fiber/v3"

	"tanulom/internal/srs"
)

// spellingLimit bounds the Progress screen's list; the rest is `total`.
const spellingLimit = 30

// SpellingItem is one word whose LATEST typed answer was accepted without the
// right marks.
type SpellingItem struct {
	NoteID    int64  `json:"noteId"`
	Direction string `json:"direction"`
	// Typed is what the learner wrote; Correct the full spelling, resolved from
	// the note at read time (never stored with the log row).
	Typed   string `json:"typed"`
	Correct string `json:"correct"`
	// Kind is "length" (á é í ó ő ú ű) or "quality" (ö ü against o u).
	Kind string `json:"kind"`
	At   string `json:"at"`
}

// SpellingResponse is GET /api/stats/spelling: a display-only list. It reads
// review_log.grade_reason and review_log.answer, writes nothing and never
// touches scheduling or any score (ADR-094).
type SpellingResponse struct {
	Items []SpellingItem `json:"items"`
	Total int            `json:"total"`
}

func (s *Server) handleStatsSpelling(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	// The latest typed answer of each card, kept only when it was an accent pass:
	// a word later typed with its marks drops off the list by itself.
	rows, err := s.db.Query(`
		SELECT c.note_id, c.direction, rl.answer, rl.grade_reason, rl.review_time
		  FROM review_log rl
		  JOIN card c ON c.id = rl.card_id
		  JOIN note n ON n.id = c.note_id
		 WHERE n.user_id = ?`+srs.NotTrashed+`
		   AND rl.id = (SELECT MAX(r2.id) FROM review_log r2
		                 WHERE r2.card_id = rl.card_id AND r2.answer != '')
		   AND rl.grade_reason IN ('accent_length', 'accent_quality')
		 ORDER BY rl.review_time DESC, rl.id DESC`, u.ID)
	if err != nil {
		return err
	}
	type row struct {
		noteID                 int64
		dir, typed, reason, at string
	}
	var found []row
	seen := map[int64]bool{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.noteID, &r.dir, &r.typed, &r.reason, &r.at); err != nil {
			rows.Close()
			return err
		}
		if seen[r.noteID] { // one line per word: its newest accent pass
			continue
		}
		seen[r.noteID] = true
		found = append(found, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	out := SpellingResponse{Items: []SpellingItem{}, Total: len(found)}
	store := s.engine().Store()
	for _, r := range found {
		if len(out.Items) >= spellingLimit {
			break
		}
		note, err := store.Note(u.ID, r.noteID)
		if err != nil {
			continue
		}
		dir := srs.Direction(r.dir)
		kind := "length"
		if r.reason == "accent_quality" {
			kind = "quality"
		}
		out.Items = append(out.Items, SpellingItem{
			NoteID: r.noteID, Direction: r.dir, Typed: r.typed,
			Correct: s.expectedAnswer(dir, note), Kind: kind,
			At: r.at,
		})
	}
	return c.JSON(out)
}
