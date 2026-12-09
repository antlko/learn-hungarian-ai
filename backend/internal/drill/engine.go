package drill

import (
	"fmt"
	"strings"
	"time"

	"tanulom/internal/curriculum"
	"tanulom/internal/morph"
	"tanulom/internal/srs"
)

// Answering a drill item.
//
// One drill answer emits the same two things a review answer does, minus the
// card: N feature reviews into the morphological state space, and one movement
// of the topic's gate. Both in ONE transaction — a topic whose accuracy advanced
// while its features did not would leave the gate and the heatmap disagreeing
// about what the learner has practised, and nothing downstream could detect it.

// Engine grades drill answers and moves the gate.
type Engine struct {
	store    *Store
	srs      *srs.Engine
	dag      *curriculum.DAG
	analyzer *morph.Analyzer
	cfg      GateConfig
}

// NewEngine wires the pieces. `srsEngine` supplies the shared scheduler so that
// a feature's FSRS state advances identically whether the evidence came from a
// review or from a drill.
func NewEngine(store *Store, srsEngine *srs.Engine, dag *curriculum.DAG,
	analyzer *morph.Analyzer, cfg GateConfig) *Engine {
	return &Engine{store: store, srs: srsEngine, dag: dag, analyzer: analyzer, cfg: cfg.normalized()}
}

// AnswerInput is one answered item.
type AnswerInput struct {
	UserID int64
	Item   Item
	Answer string
	// UsedHint caps the grade at Hard: retrieval that needed help was not
	// retrieval. Mirrors the review loop.
	UsedHint   bool
	DurationMs int64
	Origin     string
	Gate       Gate
	// AccentTolerance accepts a typed answer that differs from the expected
	// form only in diacritics. Threaded in from config by the handler; the
	// engine stays a pure function of its inputs.
	AccentTolerance bool
	// Parts is a sort item's answer: tile id -> column text.
	Parts map[string]string
}

// AnswerResult is everything the UI needs to render the outcome and the gate.
type AnswerResult struct {
	Correct bool `json:"correct"`
	// AcceptedWithAccents marks a correct-by-tolerance answer — the right form
	// minus the marks a plain keyboard cannot type. Shown, never silent.
	AcceptedWithAccents bool               `json:"acceptedWithAccents,omitempty"`
	Expected            string             `json:"expected"`
	Rating              int                `json:"rating"`
	Diff                *morph.Diff        `json:"diff,omitempty"`
	GradedFeatures      []srs.FeatureGrade `json:"gradedFeatures"`
	Progress            Progress           `json:"progress"`
	Decision            Decision           `json:"decision"`
	// FollowUp is what this specific mistake says to practise next, including
	// the honest "a drill cannot fix this" cases. See from_error.go.
	FollowUp []Target `json:"followUp,omitempty"`
	// PartResults is the per-tile verdict of a sort item, filled only after
	// grading: it carries the expected column, which stays secret until then.
	PartResults []PartResult `json:"partResults,omitempty"`
}

// Answer grades one item and applies its consequences.
func (e *Engine) Answer(in AnswerInput, now time.Time) (AnswerResult, error) {
	item := in.Item
	res := AnswerResult{Expected: item.Expected()}

	outcome := srs.Outcome{
		UsedHint: in.UsedHint,
		Duration: time.Duration(in.DurationMs) * time.Millisecond,
	}

	// Progress must be read before it is folded: the median latency the rating
	// compares against is the learner's pace BEFORE this answer, otherwise the
	// answer would be racing against itself.
	before, err := e.store.Progress(nil, in.UserID, item.TopicCode)
	if err != nil {
		return res, err
	}
	outcome.MedianDuration = time.Duration(before.MedianMs) * time.Millisecond

	var wrongFeature, errorClass string
	var personSlip bool
	answerLog := in.Answer
	var pairGrades []srs.FeatureGrade
	if item.Kind.MultiPart() {
		// One verdict for the whole item: the scheduler hears ONE review per
		// required feature, never one per tile — six reviews of a feature in the
		// same second would distort its stability.
		if err := item.CheckParts(in.Parts); err != nil {
			return res, err
		}
		results, all := item.gradeParts(in.Parts)
		res.PartResults = results
		res.Expected = ""
		outcome.Correct = all
		// A tap is recognition, not production: at most Good.
		outcome.MedianDuration = 0
		answerLog = encodeParts(item, in.Parts)
		if !all {
			errorClass = string(morph.ErrHarmony)
			if item.Kind == KindMatch {
				errorClass = string(item.matchErrorClass())
			}
		}
		if item.Kind == KindMatch {
			pairGrades = item.matchGrades(results, outcome)
		}
	} else if item.Kind.Typed() {
		d := morph.DiffForms(in.Answer, item.Expected(), e.analyzer)
		res.Diff = &d
		outcome.Correct = d.Match
		outcome.PartiallyCorrect = d.NearMatch
		wrongFeature = d.WrongFeature
		errorClass = string(d.Class)

		// Same policy as the review loop: the right form on a plain keyboard
		// passes at Good (ADR-090), with the missing mark underlined. The features the
		// item required WERE produced — the case ending was right; what was
		// dropped is a diacritic, and that is a perception gap, which
		// errorClass still reports. A harmony choice can never slip
		// through here: -ban/-ben differ in the vowel itself, not its length,
		// and the folds do not merge a with e.
		if d.AccentOnly() && in.AccentTolerance {
			outcome.Correct = true
			outcome.PartiallyCorrect = false
			outcome.Accent = srs.GradeReason(d.AccentReason())
			res.AcceptedWithAccents = true
		}
		// A right verb in the wrong person is its own mistake, and one the diff
		// cannot see: it does not know which person was asked for.
		if item.Kind == KindPerson && !outcome.Correct {
			d, personSlip = classifyPerson(d, item, in.Answer, e.analyzer)
			res.Diff = &d
			outcome.PartiallyCorrect = d.NearMatch
			wrongFeature = d.WrongFeature
			errorClass = string(d.Class)
		}
	} else {
		// A choice item is graded by string equality, case-insensitively: the
		// options came from the server, and a sentence-initial capital is not a
		// mistake.
		outcome.Correct = strings.EqualFold(strings.TrimSpace(in.Answer), item.Expected())
		if item.Kind == KindQword || item.Kind == KindScene {
			// A tap is recognition, not production: at most Good. Dropping the
			// learner's median removes the only path to Easy.
			outcome.MedianDuration = 0
		}
		if !outcome.Correct {
			errorClass = string(classifyChoice(item, in.Answer, e.analyzer))
			if errorClass == string(morph.ErrHarmony) {
				wrongFeature = item.Headline
			}
		}
	}
	res.Correct = outcome.Correct

	rating := srs.DeriveRating(outcome)
	res.Rating = int(rating)

	// Only the features the item required, and — when the diff localised the
	// failure — only the one that was actually wrong. Charging a learner for the
	// case when they got the case right and the harmony wrong is exactly the
	// noise this project refuses to put in the heatmap.
	grades := srs.RequiredFeatures(item.FeatureIDs, outcome, wrongFeature)
	if item.Kind == KindMatch {
		grades = pairGrades
	}
	if personSlip {
		// Wrong person, right verb AND right features: nothing the item required
		// was shown to be missing, nor shown to be held. The attempt still counts
		// against the gate; the feature state is left alone.
		grades = nil
	}
	res.GradedFeatures = grades

	after := Fold(before, item.Phase, outcome.Correct, in.DurationMs, e.cfg)
	decision := Evaluate(after, in.Gate, e.cfg)
	after = Apply(after, decision, now)
	res.Progress, res.Decision = after, decision

	tx, err := e.store.DB().Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after a successful commit

	// The origin comes off the SERVED item, not off the request: the client
	// never sees it, so a placement probe cannot be laundered into ordinary
	// practice or the reverse.
	origin := item.Origin
	if in.Origin != "" {
		origin = in.Origin
	}
	if origin == "" {
		origin = "drill"
	}
	if err := e.srs.GradeFeatures(tx, in.UserID, grades, 0, outcome, origin, now); err != nil {
		return res, err
	}
	if err := e.store.AppendAttempt(tx, in.UserID, Attempt{
		TopicCode: item.TopicCode, Kind: item.Kind, Phase: item.Phase,
		Prompt: promptOf(item), Expected: item.Expected(), Answer: answerLog,
		Correct: outcome.Correct, DurationMs: in.DurationMs,
		FeatureIDs: item.FeatureIDs, ErrorClass: errorClass, Origin: origin,
		ItemKey: item.Key(), SentenceID: item.SentenceID,
	}); err != nil {
		return res, err
	}
	if err := e.store.SaveProgress(tx, in.UserID, after); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("commit drill answer: %w", err)
	}

	// A tolerated accent miss still produces its follow-up: the answer PASSED,
	// but the dropped mark is a real perception gap and the diagnosis
	// is the whole point of classifying it. Tolerance changes the
	// grade, not the diagnosis.
	if !outcome.Correct || res.AcceptedWithAccents {
		res.FollowUp = FromError(morph.ErrorClass(errorClass), wrongFeature, item.FeatureIDs, e.dag)
	}
	return res, nil
}

// classifyChoice works out what a wrong multiple-choice pick means.
//
// A choice item has no typed string to diff, but the option the learner picked
// still says something: choosing `házben` over `házban` is a harmony error, and
// choosing `házba` over `házban` is a case error. Reusing the same classifier as
// the review diff keeps one vocabulary of mistakes across the whole app.
func classifyChoice(item Item, chosen string, a *morph.Analyzer) morph.ErrorClass {
	if strings.TrimSpace(chosen) == "" {
		return morph.ErrUnknown
	}
	switch item.Kind {
	case KindConjugation:
		return morph.ErrDefinite
	case KindCase:
		return morph.ErrCase
	case KindAllomorph:
		return morph.ErrHarmony
	case KindQword:
		return classifyQword(item.Expected(), chosen)
	case KindScene:
		return classifyScene(item, chosen)
	case KindSort:
		return morph.ErrHarmony
	}
	d := morph.DiffForms(chosen, item.Expected(), a)
	if d.Class == morph.NoError {
		return morph.ErrUnknown
	}
	return d.Class
}

// promptOf renders a stable, language-neutral description of the item for the
// attempt log. Not shown to the learner — the UI renders PromptKey — but a log
// row that cannot be read back is not a log.
func promptOf(item Item) string {
	parts := []string{item.PromptKey}
	if item.Lemma != "" {
		parts = append(parts, item.Lemma)
	}
	if item.Headline != "" {
		parts = append(parts, item.Headline)
	}
	if item.Frame != "" {
		parts = append(parts, item.Frame)
	}
	return strings.Join(parts, " · ")
}
