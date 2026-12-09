package srs

import (
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

// The answer explanation: what this answer did to the card, in numbers the
// screen can turn into a sentence. It exists because a bare "+0" next to a
// correct answer is unreadable; the reason and the next step have to come from
// the server that rated the answer, not be guessed client-side. ADR-091 (amends
// ADR-039 and ADR-070).

// MarkProjection is when a card is expected to reach its next progress mark,
// assuming correct answers from here. A DATE only: FSRS has no "N more
// answers" threshold and none is invented (ADR-039).
type MarkProjection struct {
	// Mark is the progress mark: 20 (scheduled in days), 70 (mature), 100.
	Mark       int       `json:"mark"`
	ApproxDate time.Time `json:"approxDate"`
}

// Explain is one answer's effect on its card.
type Explain struct {
	// Rating is the stored rating (1-4); Reason is why (GradeReason).
	Rating Rating      `json:"rating"`
	Reason GradeReason `json:"reason"`

	ProgressBefore int `json:"progressBefore"`
	ProgressAfter  int `json:"progressAfter"`
	// StepBefore/StepAfter are 1-based positions on the minute-scale ladder,
	// 0 when the card is not on it; StepTotal is the ladder's length.
	StepBefore int `json:"stepBefore"`
	StepAfter  int `json:"stepAfter"`
	StepTotal  int `json:"stepTotal"`
	// StepAdvanced: the answer moved the card up the ladder or off it.
	StepAdvanced bool      `json:"stepAdvanced"`
	NextDue      time.Time `json:"nextDue"`
	// NextMark is absent at 100 or when no mark is reachable in the horizon.
	NextMark *MarkProjection `json:"nextMark,omitempty"`
}

// stepPos is the 1-based ladder position of a state, 0 when off the ladder.
func stepPos(st CardState, sched *Scheduler) (pos, total int) {
	left, total := stepsFor(st, sched)
	if total == 0 {
		return 0, 0
	}
	return total - left + 1, total
}

// ExplainAnswer builds the explanation from the state before and after.
func ExplainAnswer(before, after CardState, rating Rating, reason GradeReason,
	sched *Scheduler, now time.Time) Explain {
	mb := MemoryFor(before, sched, now, false)
	ma := MemoryFor(after, sched, now, false)
	sb, tb := stepPos(before, sched)
	sa, ta := stepPos(after, sched)
	total := ta
	if total == 0 {
		total = tb
	}
	onLadder := before.IsNew() || before.State == int(fsrs.Learning) || before.State == int(fsrs.Relearning)
	advanced := onLadder && rating != Again &&
		(after.State == int(fsrs.Review) || sa > sb)
	return Explain{
		Rating: rating, Reason: reason,
		ProgressBefore: mb.Progress, ProgressAfter: ma.Progress,
		StepBefore: sb, StepAfter: sa, StepTotal: total,
		StepAdvanced: advanced,
		NextDue:      after.Due,
		NextMark:     ProjectMark(after, sched, now),
	}
}

// projectionHorizon bounds the dry run; a card that needs more correct answers
// than this to reach its next mark gets no date rather than a wild one.
const projectionHorizon = 12

// ProjectMark dry-runs Good answers, each given when the card falls due, on a
// COPY of the state with fuzz off, and returns the date the card first reaches
// the next progress mark (20, 70 or 100). Pure: nothing is stored, and the
// maths is the scheduler's own (ADR-003). Nil when already at 100 or when the
// mark is not reached within the horizon.
func ProjectMark(st CardState, sched *Scheduler, now time.Time) *MarkProjection {
	cur := progressOf(MemoryFor(st, sched, now, false))
	target := 0
	for _, m := range []int{20, 70, 100} {
		if cur < m {
			target = m
			break
		}
	}
	if target == 0 {
		return nil
	}
	p := sched.params
	p.EnableFuzz = false
	det := &Scheduler{fsrs: fsrs.NewFSRS(p), params: p}

	t := now
	for range projectionHorizon {
		if st.Due.After(t) {
			t = st.Due
		}
		next, _, err := det.Review(st, Good, t)
		if err != nil {
			return nil
		}
		st = next
		if progressOf(MemoryFor(st, det, t, false)) >= target {
			return &MarkProjection{Mark: target, ApproxDate: t}
		}
	}
	return nil
}
