package srs

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Plain-word notes (kind 'vocab', ADR-095).
//
// A vocab note is one lemma in dictionary form with a meaning: no sentence,
// no target span (-1/-1, so a cloze is never created and no feature is ever
// graded), directions recognize + produce only. It lives in the SAME card
// table and FSRS state space as every other note and answers through the same
// Engine.Answer; only the scope (ScopeWords) tells it apart.

// VocabDirections is what a plain word is reviewed in. Fixed, not taken from
// the learner's direction plan: a plain word has nothing to cloze, and audio
// directions need a recording the card does not carry.
var VocabDirections = []Direction{Recognize, Produce}

// VocabSource is note.source for plain-word notes. It is not `course:…`, so the
// pile arithmetic never mistakes one for a course note.
const VocabSource = "words"

// FindVocab returns the learner's vocab note for a lemma, if any, and whether it
// is in the trash.
func (s *Store) FindVocab(userID, lemmaID int64) (noteID int64, trashed bool, err error) {
	err = s.db.QueryRow(`
		SELECT id, trashed_at IS NOT NULL FROM note
		 WHERE user_id = ? AND kind = 'vocab' AND lemma_id = ?
		 LIMIT 1`, userID, lemmaID).Scan(&noteID, &trashed)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find vocab note: %w", err)
	}
	return noteID, trashed, nil
}

// LemmaStatus reports the learner's declaration for a lemma ("" when none).
func (s *Store) LemmaStatus(userID, lemmaID int64) (string, error) {
	var st string
	err := s.db.QueryRow(`SELECT status FROM lemma_state WHERE user_id = ? AND lemma_id = ?`,
		userID, lemmaID).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return st, err
}

// VocabCandidates lists the lemmas the learner already has a live sentence note
// for and has not declared known or ignored, and that have no vocab note yet
// (live or set aside). The words the learner is already studying, never new
// ones: adding cards is the learner's act, and the daily budget still governs
// when each appears.
func (s *Store) VocabCandidates(userID int64) ([]int64, error) {
	rows, err := s.db.Query(`
		SELECT DISTINCT n.lemma_id
		  FROM note n
		 WHERE n.user_id = ? AND n.trashed_at IS NULL AND n.kind <> 'vocab'
		   AND n.lemma_id IS NOT NULL AND n.lemma_id <> 0
		   AND NOT EXISTS (SELECT 1 FROM lemma_state ls
		                    WHERE ls.user_id = n.user_id AND ls.lemma_id = n.lemma_id
		                      AND ls.status IN ('known','ignored'))
		   AND NOT EXISTS (SELECT 1 FROM note v
		                    WHERE v.user_id = n.user_id AND v.lemma_id = n.lemma_id
		                      AND v.kind = 'vocab')
		 ORDER BY n.lemma_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("vocab candidates: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CreateVocab makes the plain-word note for a lemma and puts the lemma into the
// learning state (never over a learner's `known`/`ignored`). The caller has
// already checked there is none.
func (s *Store) CreateVocab(userID, lemmaID int64, lemma, glossRU, glossEN string, now time.Time) (int64, error) {
	id, _, err := s.createNote(Note{
		UserID: userID, Kind: "vocab", LemmaID: &lemmaID, HU: lemma, TargetForm: lemma,
		TargetStart: -1, TargetEnd: -1, GlossRU: glossRU, GlossEN: glossEN, Source: VocabSource,
	}, VocabDirections, now, func(tx *sql.Tx) error {
		// Same transaction as the note: never a card without its lemma status.
		_, err := tx.Exec(`
			INSERT INTO lemma_state (user_id, lemma_id, status) VALUES (?,?,'learning')
			ON CONFLICT(user_id, lemma_id) DO UPDATE SET status='learning'
			 WHERE lemma_state.status = 'new'`, userID, lemmaID)
		return err
	})
	return id, err
}
