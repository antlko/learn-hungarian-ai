package api

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"tanulom/internal/srs"
)

// Plain-word cards (ADR-095). One lemma in dictionary form with its meaning,
// reviewed in recognize + produce, never a sentence.

// vocabBulkCap bounds one «add my words» press. The daily new budget governs
// when cards appear; the cap only keeps a single request small.
const vocabBulkCap = 300

// VocabStatusResponse says how many of the learner's words could become cards.
type VocabStatusResponse struct {
	// Eligible counts lemmas with a live sentence card, no «Знаю», no word card
	// yet, and a meaning in the pack.
	Eligible int `json:"eligible"`
}

// AddVocabRequest adds one word (lemmaId) or, with no lemmaId, the learner's
// eligible words in bulk.
type AddVocabRequest struct {
	LemmaID *int64 `json:"lemmaId,omitempty"`
}

// AddVocabResponse reports what happened.
type AddVocabResponse struct {
	Added int `json:"added"`
	// Already is true for the single-word form when a card already existed
	// (a set-aside one is put back).
	Already bool `json:"already,omitempty"`
	// More is the number of eligible words left after a capped bulk add.
	More int `json:"more"`
}

// vocabCandidates resolves candidate lemma ids against the pack: a word the
// pack has no meaning for would be an unanswerable card, so it is left out.
func (s *Server) vocabCandidates(userID int64) ([]int64, map[int64]packLemma, error) {
	ids, err := srs.NewStore(s.db.DB).VocabCandidates(userID)
	if err != nil {
		return nil, nil, err
	}
	byID, err := s.lemmaData(ids)
	if err != nil {
		return nil, nil, err
	}
	out := ids[:0]
	for _, id := range ids {
		if d, ok := byID[id]; ok && d.Lemma != "" && (d.GlossRU != "" || d.GlossEN != "") {
			out = append(out, id)
		}
	}
	return out, byID, nil
}

func (s *Server) handleVocabStatus(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	ids, _, err := s.vocabCandidates(u.ID)
	if err != nil {
		return err
	}
	return c.JSON(VocabStatusResponse{Eligible: len(ids)})
}

func (s *Server) handleAddVocab(c fiber.Ctx) error {
	u, err := mustUser(c)
	if err != nil {
		return err
	}
	var req AddVocabRequest
	if len(c.Body()) > 0 {
		if err := decode(c, &req); err != nil {
			return err
		}
	}
	store := srs.NewStore(s.db.DB)
	now := time.Now()

	if req.LemmaID != nil {
		return s.addOneVocab(c, store, u.ID, *req.LemmaID, now)
	}

	ids, byID, err := s.vocabCandidates(u.ID)
	if err != nil {
		return err
	}
	out := AddVocabResponse{}
	for i, id := range ids {
		if i >= vocabBulkCap {
			out.More = len(ids) - i
			break
		}
		d := byID[id]
		if _, err := store.CreateVocab(u.ID, id, d.Lemma, d.GlossRU, d.GlossEN, now); err != nil {
			return err
		}
		out.Added++
	}
	return c.JSON(out)
}

func (s *Server) addOneVocab(c fiber.Ctx, store *srs.Store, userID, lemmaID int64, now time.Time) error {
	if lemmaID <= 0 {
		return badRequest("lemmaId is invalid")
	}
	status, err := store.LemmaStatus(userID, lemmaID)
	if err != nil {
		return err
	}
	// «Знаю» and ignored are the learner's own declarations; a card must not
	// quietly override them.
	if status == "known" || status == "ignored" {
		return fiber.NewError(fiber.StatusConflict, "this word is marked as known")
	}
	existing, trashed, err := store.FindVocab(userID, lemmaID)
	if err != nil {
		return err
	}
	if existing != 0 {
		if trashed {
			if _, err := store.Restore(userID, existing); err != nil {
				return err
			}
		}
		return c.JSON(AddVocabResponse{Already: true})
	}
	byID, err := s.lemmaData([]int64{lemmaID})
	if err != nil {
		return err
	}
	d, ok := byID[lemmaID]
	if !ok || d.Lemma == "" || (d.GlossRU == "" && d.GlossEN == "") {
		return fiber.NewError(fiber.StatusNotFound, "no meaning for this word in the dictionary")
	}
	if _, err := store.CreateVocab(userID, lemmaID, d.Lemma, d.GlossRU, d.GlossEN, now); err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(AddVocabResponse{Added: 1})
}
