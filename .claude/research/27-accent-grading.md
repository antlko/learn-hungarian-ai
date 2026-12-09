# R27 — Grading an answer that lacks diacritics

Written 2026-12-09 for ADR-090 and ADR-091. It adds **no study of its own**: no Hungarian-specific work on keyboard-diacritic tolerance was found, so what follows is reasoning from [R1](01-retrieval-practice.md), [R3](03-fsrs.md) and [R24](24-written-corrective-feedback.md), plus one measured fact about the scheduler we ship.

## Claims and how far they carry

### 1. A retrieved answer is a retrieval, whatever the keyboard — confidence: medium (reasoning)

The testing effect ([R1](01-retrieval-practice.md)) rests on producing the item from memory. A learner who types `onnel` for `önnel` produced the word; what is missing is a mark a plain keyboard cannot type. Counting that as "hard" says "your memory was weak" when the evidence is "your keyboard was". Grading should record the retrieval as a success.

### 2. Missing marks are still worth telling the learner — confidence: medium

Vowel length (`hat`/`hát`) and rounding (`o`/`ö`) change words, and are perception problems with L1 Russian/English ([R24](24-written-corrective-feedback.md) on feedback that names the error). So the pass stays visible, never silent, and names the class correctly: ö against o is a different SOUND, á against a is a LONG vowel. The `spell` direction is exempt because it trains exactly this.

### 3. A derived Hard can stall a learning card — confidence: high (measured)

In go-fsrs v4 (our wrapped scheduler, [R3](03-fsrs.md), ADR-003) Hard on a card in Learning or Relearning does not decrement the remaining steps: the card repeats the step. Measured on our log: an accepted no-diacritics answer rated Hard left the card at "step 1 of 2", progress 6, "+0", every time. An answer the learner did not get wrong therefore cost them progress. Hard now comes from one thing only, a hint (retrieval that needed help), or from the learner's own self-grade on receptive cards. A slow answer no longer derives Hard either: speed is measured elsewhere (`morph_state.median_ms`) and is not an error.

### 4. Replay must use what was stored — confidence: high (design)

Old logs contain Hard ratings derived under the old rule. Re-deriving ratings during replay would rewrite history. The stored `rating` is authoritative; `grade_reason` is an explanation, never an input.

### 5. "How many more answers" is not knowable — confidence: high

FSRS has no correct-in-a-row threshold ([R3](03-fsrs.md), ADR-039). The next progress mark can only be projected as a date, by dry-running Good at each due date on a copy of the state, and the date is labelled approximate and conditional on correct answers.

## What this changes in our code

- `srs.DeriveRating`: Hard only from a hint; an accent-only pass is Good (never Easy); slowness no longer lowers the rating. `srs.Outcome.Accent`, `srs.GradeReason`, `srs.DeriveReason`.
- Migration 00026 `review_log.grade_reason` (NULL = unknown, nothing backfilled); `Engine.Answer` writes it; replay never reads it.
- `morph.Diff.AccentReason`; `gradeTyped` and `drill.Engine.Answer` set `Outcome.Accent` and stop setting `PartiallyCorrect` for tolerated answers.
- `AnswerResponse.explain` (`srs.Explain`, `srs.ProjectMark`); the review UI shows a green verdict with the right spelling note and the reason whenever the progress bar did not move.
