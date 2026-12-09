# R28 — Leeches: labelling a card that keeps failing

Written 2026-12-09 for ADR-093. It adds **no study of its own**: it applies [R3](03-fsrs.md), [R18](18-sessions-and-progress.md) and [R20](20-practice-and-progress.md), plus a convention from spaced-repetition practice recalled from memory (no web access when this was written). **The threshold is a heuristic, not a finding.**

## Claims and how far they carry

### 1. Some items fail again and again, and repeating them unchanged rarely helps — confidence: low-medium

Spaced-repetition tools (Anki's "leech" feature; SuperMemo's "difficult item" handling) name a card that has lapsed many times, and the common advice is to change the card or the way it is learned (a mnemonic, a better example, splitting it), not to keep repeating it. We know this as community practice and from the tools' own documentation, not from a controlled study; treat it as a rule of thumb.

### 2. Anki's default threshold is 8 lapses — confidence: convention

Anki flags a card as a leech at 8 lapses by default. We borrow the number as a label threshold only (`srs.LeechLapses`). It is not derived from FSRS: [R3](03-fsrs.md) gives no "N lapses" rule, and a stored `card.lapses` is a plain counter the scheduler does not read for scheduling decisions.

### 3. Do not hide or suspend on the learner's behalf — confidence: medium (project principle)

Anki can auto-suspend a leech. We do not: a suspension is a change of schedule made without being asked, and [R18](18-sessions-and-progress.md) and [R20](20-practice-and-progress.md) keep progress figures a faithful report, not a lever. The label says what the history shows («ошибок уже 8») and offers the two things the app already has: ask the tutor to explain the word, or mark it «Знаю» (a learner's own call, reversible).

### 4. The label must not become a score — confidence: high (project rule)

It is a plain chip with a sentence, no counter-badge, no streak of "leeches cleared". It is derived from the stored lapse count at read time, so it appears and disappears with the data.

## What this changes in our code

- `srs.LeechLapses = 8` (exported) and `srs.IsLeech(lapses)`; `srs.Memory.Leech`; `LemmaMemory.Leech` and `LemmaCardMemory.Leech` on the word inspector's DTO.
- A «трудное слово» chip with one plain suggestion in the word inspector and under the review card's progress line.
- No migration, no scheduling change, no auto-suspend.
