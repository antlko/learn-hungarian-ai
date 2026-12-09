# Architecture

How the system behaves. Read this before changing anything structural.

**Read first:** [`.claude/DECISIONS.md`](../.claude/DECISIONS.md) for *why* the shape is what it
is. This document describes the *what*.

---

## 1. Shape

A **static Go binary** embeds the built Vue SPA and serves both the API and the UI on one port.
Optional sidecars add speech, translation and an LLM. Nothing in v1.0 requires a sidecar.

```
                    ┌──────────────────────────────────────────┐
   browser ────────►│ tanulom  (one static binary, distroless) │
                    │  ┌────────────────────────────────────┐  │
                    │  │ Fiber v3 · API + SPA catch-all     │  │
                    │  ├────────────────────────────────────┤  │
                    │  │ srs · morph · mining · drill      │  │
                    │  │ curriculum · course · stats · lang │  │
                    │  └───────┬──────────────────┬─────────┘  │
                    │          ▼                  ▼            │
                    │   tanulom.db          langpack-hu-vN     │
                    │   (read-write)        (read-only, ATTACH)│
                    └──────────┬───────────────────────────────┘
                               │  optional, probed at runtime
              ┌────────────────┼─────────────────┬──────────────┐
              ▼                ▼                 ▼              ▼
        services/mt      services/tts      services/asr     any OpenAI-
        NLLB-200         Piper             faster-whisper   compatible LLM
```

---

## 2. The two state spaces — the core idea

Everything distinctive follows from refusing to treat a wordform as an atom.

```
  "házaimban"
       │
       ▼  internal/morph — indexed lookup in the language pack
  ┌────────────────────────────────────────────────┐
  │ lemma: ház                                     │
  │ feats: Case=Ine | Number[psor]=Plur |          │
  │        Person[psor]=1 | Number=Sing            │
  │ segmentation: ház + a + im + ban               │
  └───────┬──────────────────────────┬─────────────┘
          ▼                          ▼
   lemma_state[ház]          morph_state[Case=Ine]
   (FSRS-6 state)            morph_state[Number[psor]=Plur]
                             morph_state[Person[psor]=1]
                                   (FSRS-6 state each)
```

Hungarian UD exposes **22 case values** plus mood, verb form, definiteness, possessor marking,
voice, aspect and degree — roughly **120 teachable atoms** after merging allomorph variants.
Inventory in [R17](../.claude/research/17-hungarian-nlp-stack.md).

**What this unlocks:**

| Capability | Why it needs two spaces |
|---|---|
| Real `n+1` | `elmentem volna` has *zero* unknown lemmas and *two* unknown features. Lemma-only counting calls it easy; it isn't. |
| Per-suffix weakness map | "Your inessive is solid; your conditional is at 0.41 retrievability" is only expressible if features have their own state. |
| Targeted generation | LLM prompts carry the known-lemma set *and* the feature to drill. |
| Honest progress | You cannot fake B1 by grinding vocabulary while morphology rots. |

---

## 3. Data ownership

Two SQLite files in the data dir, plus one YAML.

| Store | Holds | Mutability |
|---|---|---|
| `config.yaml` | settings: review params, mining weights, drill thresholds, service endpoints | hand-editable; app writes atomically |
| `tanulom.db` | users, sessions, **secrets**, notes, cards, review logs, both state spaces, texts, drills, the listening ledger, the daily ledger, checkpoints, corrections, `course_progress` | read-write |
| `langpack-hu-vN.sqlite` | lemmas, wordforms, paradigms, features, sentences, curriculum, n-grams, the guided course (`course_unit`, `course_word`) and the hand-off catalogue (`resource`) | **read-only**, `ATTACH`ed |

**Invariants.**

1. **`config.yaml` is mutated only via `Server.updateConfig`** — clone → mutate → validate →
   atomic save (temp+rename) → swap under lock. Never touch `s.cfg` directly.
2. **Secrets never go in YAML.** API keys live in `tanulom.db`, are stripped from DTOs (only a
   `secrets: {key: true}` presence flag is exposed), and are preserved on `PUT` when omitted.
3. **The language pack is never written to.** Learner corrections to a bad analysis go in
   `morph_correction` in the user DB and are applied as an overlay at lookup time.
4. **`normalize()` fills zero fields only.** Changing a default affects new installs and unset
   fields — never silently rewrites a user's stored values.
5. **Migrations are embedded and run inside `db.Open`.** There is no migrate command and the
   distroless image has no shell to run one. Never edit an applied migration.
6. **The split follows who owns the fact.** An ordering of Hungarian vocabulary is language
   content, so the syllabus is in the pack; which units a learner took up is learner state, so
   `course_progress` is in the user DB. Note what `course_progress` does *not* hold: a
   "completed" flag. A unit is done when its words are in the review deck — see [§5.11](#511-the-guided-course--internalcourse).

---

## 3a. Pack bootstrap

**There is always a pack.** The binary embeds one (`internal/lang/starter.go`), and
`lang.EnsurePack` installs it into the data directory on first boot — gunzip beside the target,
**prove it opens**, then rename into place.

Two failures shaped this:

- **An app that boots into "download a language pack" is a build step wearing a UI.** Every
  screen except Settings is dead, and the newcomer is asked to solve a distribution problem
  before reading a word of Hungarian. The starter pack — the whole curriculum and course, the
  5,725 lemmas with their 587,898 forms and glosses (and all 1,938 course words), 12,858
  sentences it can fully explain — is 19.8 MB
  gzipped in the binary and is enough to work through the first
  months for real. The 252 MB full pack is an **upgrade** that widens the vocabulary, built with
  `make langpack`; it is offered, never required.
- **`lang.Detect` verifies that a candidate opens, rather than trusting the filename.** A
  truncated download or an interrupted copy leaves a zero-byte `langpack-hu-v1.sqlite`, which
  the old name-only check reported as present. The server then started with morphology, reading,
  drills and the curriculum all dead, behind a message telling the user to
  download a pack that was, as far as they could see, already there. Verifying costs one `Open`
  per candidate at startup, and newest-first means a working older pack beats a broken new one.

`EnsurePack` runs before the pack is opened, so a corrupt file is *replaced* rather than merely
reported. If even that fails the server still boots and every language route answers 503 — the
same honest degradation as an absent sidecar — and the log says why.

`GET /api/bootstrap` therefore reports `packPresent: true` on a fresh install.
`pack_meta.edition` distinguishes `starter` from `full`, so the UI can offer the upgrade without
guessing from the file size.

---

## 4. Package graph

Import direction matters; these are the edges that prevent cycles. Every edge below is a real
import — `grep -h '"tanulom/internal/' internal/<pkg>/*.go` reproduces the list.

```
cmd/tanulom
    └── api ──┬── config ── state
              ├── db (goose migrations, embedded)
              ├── auth
              ├── lang ── (embeds the starter pack; opens + ATTACHes)
              ├── morph ── lang
              ├── srs ── db
              ├── mining ── (pure: text and rows in, scores out)
              ├── curriculum ── lang
              ├── course ── lang
              ├── drill ── curriculum, morph, srs, lang, db
              ├── stats ── db
              ├── mt ── config (optional sidecar; a nil client is "switched off")
              ├── components ── (embeds services/mt; installs + supervises it as a child; imports nothing from internal/)
              ├── llm ── config (OpenAI-compatible chat, blocking and streamed)
              ├── tutor ── llm, db (the embedded reference corpus, retrieval, topic inference, the prompt, threads)
              └── web (//go:embed all:dist)

    reserved, empty until v1.1:  corpus · speech · media
```

`internal/mining` imports nothing from `internal/` at all: ingestion, coverage and the `n+1`
scorer take plain values, which is what makes them cheap to test. `internal/course` sits beside
`curriculum` rather than under it — one owns the order rules arrive in, the other the order
words do, and neither should know about the other's DAG.

**Never:** `lang` or `morph` importing `srs` (they are language knowledge, not learner state).
**Never:** `srs` importing `drill` (the scheduler must not know about exercise types).
**Never:** `course` importing `srs` — the syllabus is pack content; the join to the learner's
deck happens in `api` (`Server.inPlaySet`), because `lemma_state` keys on the pack's `lemma_id`
across two separate databases.
**Never:** `llm` importing anything that would let it write cards directly — generation goes
through `corpus` attestation and then through the normal note-creation path.
**Never:** `tutor` importing `srs`, `drill` or `course`, or anything under `internal/api`
writing tutor output into `note`, `card`, `user_gloss` or either state space. The tutor
explains; it mints nothing ([ADR-027](../.claude/DECISIONS.md#adr-027)), and
`handlers_tutor_test.go` counts those tables before and after a question.
**Never:** `mt` output reaching a note, a gloss or a graded answer. It is a display-only crib,
labelled with the model that wrote it wherever it appears
([ADR-014](../.claude/DECISIONS.md#adr-014)); the guardrail `corpus` provides for generated
Hungarian cannot catch a translation that is merely wrong, so labelling is the whole defence.

**Never:** `writing` importing anything but the standard library and `x/text` (it is pure: topics,
prompt, parser, anchoring), or `internal/api` writing a check into `note`, `card`, `user_gloss` or
either state space — the writing check marks, it mints nothing
([ADR-085](../.claude/DECISIONS.md#adr-085)). `writing_check` stores only the raw model answer and
the text that was checked; `handlers_writing.go` re-runs `writing.Parse` + `writing.Anchor` on every
read, so the DTO (segments, anchored flags, dictionary-unattested words, lesson link verified against
the pack) always reflects the current parser. The local check is an SSE stream on `llm.Client.Stream`
with a per-learner single-flight (`Server.writingFlights`) that stores its result via `Server.bg`
even if the browser has gone.

`internal/export` is **gone**, with the `.apkg`/CSV/backup endpoints it served. Data safety is a
filesystem property here: the data directory is self-contained, so a backup is a `tar` of a
volume and a restore is putting it back ([SELFHOSTING.md](SELFHOSTING.md#backup-and-restore)).

---

## 5. Key algorithms

### 5.1 `n+1` sentence scoring — `internal/mining/score.go`

```
known(lemma)   := status = 'known' OR retrievability(lemma_state) ≥ θr     θr default 0.80
known(feature) := retrievability(morph_state) ≥ θr
unknown(S)     := |lemmas ∉ known| + w_f · |features ∉ known|              w_f default 0.7

score(S) = a₁ · gauss(unknown(S); μ=1.5, σ=0.8)     // the n+1 sweet spot
         + a₂ · [elementCoverage(S) ≥ 0.90]          // comprehensibility floor  [R6]
         + a₃ · utility(new lemmas)                  // frequency-weighted payoff
         + a₄ · relevance(current curriculum topic)
         + a₅ · lengthFit(n; target 6–14)
         − a₆ · dupPenalty(S)
```

All weights in `config.yaml` under `mining:`. Tunable without a rebuild.

### 5.2 Dual-space review emission — `internal/srs/emit.go`

One cloze or produce answer emits **1 card review + N feature reviews**.

| Outcome | FSRS rating |
|---|---|
| correct, latency < learner's median | `Easy` (4) |
| correct, normal or slow latency | `Good` (3) |
| correct, accent-only pass by tolerance | `Good` (3), never `Easy`; reason `accent_length`/`accent_quality` |
| correct after a hint (or a self-graded «Трудно») | `Hard` (2) |
| incorrect | `Again` (1) |

Hard is derived from a hint only: on a Learning/Relearning card go-fsrs repeats the step on Hard, so
a Hard from accent or slowness would stall a card the learner answered correctly (ADR-090,
[R27](../.claude/research/27-accent-grading.md)). The reason is stored in `review_log.grade_reason`
(NULL = unknown, written before migration 00026) and replay never reads it. `Engine.Answer` also
returns `srs.Explain` (rating, reason, step and progress before/after, exact `nextDue`, and
`srs.ProjectMark`: the date the next 20/70/100 mark is reached by dry-running Good at each due date
on a fuzz-free copy, ≤12 iterations; ADR-091) — dates only, no «N more answers».

**Only features actually required by the item are graded** — derived from the blanked span's
`feats`, not from every token in the sentence. Grading unrequired features is what would turn
the heatmap into noise.

### 5.3 New-card governor — `internal/srs/forecast.go`

Simulate 90 days from the current stability distribution, new-card limit `L`, desired retention
`R`. If projected peak load exceeds `daily_minutes / median_seconds_per_review`, **refuse to
raise `L`** and render the curve. The learner may override — after seeing it.

This exists because the brief names review-avalanche as the single most common cause of quitting.

### 5.4 Corpus attestation — `internal/corpus/attest.go` *(v1.1, not yet written)*

2–4-grams of any LLM-generated Hungarian are checked against the pack's `ngram` index.
Unattested spans are marked *«не подтверждено корпусом» / "not attested in corpus"* and
**cannot become a card without an explicit override**. See
[R10](../.claude/research/10-llm-tutors.md).

The `ngram` index ships in both packs already — it is tiny and it is a guardrail — but
`internal/corpus` does not exist until Phase 9 brings the LLM in. Nothing generates
Hungarian in v1.0, so there is nothing yet for it to guard.

### 5.5 The blocked → interleaved gate — `internal/drill/schedule.go`

A pure function of the learner's counters. Same numbers in, same verdict out — which is what
lets the UI show the learner the exact rule the server applied.

```
phase(topic) :=
    locked        if a prerequisite has not itself reached `interleaved`,
                  or the listening gate is shut                             [R15]
    explained     if no generator can build items for this topic
    blocked       if rolling_accuracy(window = drill.gateWindow) < gateThreshold
    interleaved   if that accuracy >= gateThreshold
    mastered      if interleaved_accuracy(window = masteryWindow) >= masteryThreshold
                  AND, for a motor-skill topic, median latency <= harmonyLatencyMs
```

Four things about this are load-bearing:

1. **A prerequisite counts as met at `interleaved`, not at `mastered`.** Requiring mastery of
   every ancestor would serialise a two-year curriculum into a crawl. [R5]'s floor is about
   whether the learner can absorb the load of the topic in front of them.
2. **`explained` exists so an un-drillable topic cannot wall off the curriculum.** The alphabet
   has a real rule card and no exercises; it teaches by explanation and does not gate.
3. **Two accuracy windows, not one.** The gate window counts *every* answer, so the fallback can
   see a collapse. The mastery window counts only answers served under interleaving — otherwise
   a learner could reach "mastered" without ever having had to discriminate.
4. **The door swings both ways, with hysteresis.** Below `gateThreshold − hysteresis` a topic
   falls back to `blocked` — from `mastered` too, all the way down, because if the learner can
   no longer do it at all then mixing it with confusable items is exactly wrong.

### 5.6 Drill item generation — `internal/drill/generate.go`

Six generators, chosen per topic from the features it teaches rather than from a table, so
adding a topic to the pack needs no code change: `allomorph | case | conjugation | cloze |
transform | mcq`.

Two rules constrain every one of them.

- **The correct answer must be attested.** Distractors may be constructed — a wrong allomorph is
  not a word, which is the point — but the form marked right has to be one the language has.
  Resolution goes through `internal/morph/forms.go`, never through the pack's `paradigm` table,
  which is generator-only and disagrees with the dictionary in places.
- **An item declares exactly the features it required.** A harmony item grades
  `Skill=VowelHarmony` alone; a case choice between forms of one noun does not grade harmony at
  all, because every option shares the stem's harmony class.

Phase decides the mix. `blocked` serves **one kind** per session (the least recently used choice
kind; typed kinds join after >= 10 correct blocked attempts); `interleaved` shuffles kinds and contrasts
minimally different items — `-ban` against `-ba` of the *same* noun, definite against indefinite
of the *same* verb. Variety is not the mechanism; discriminability is. [R5]

**Variety and anti-repetition** ([ADR-086](../.claude/DECISIONS.md#adr-086), [R25]; *accepted,
implementation in progress*). Three more kinds join the six: `person` (typed; an attested sentence
with the verb blanked; grades the topic's own features, never Person/Number), `qword` (choice of
question word for a highlighted noun) and `sort` (tap tiles into suffix columns; each feature is
graded **once** per item, Again if any tile carrying it is wrong, else Good at most). `cloze`
shows the lemma in brackets after the gap. A per-user, per-topic **filter** built from
`drill_attempt` (`item_key`, `corpus_sentence` — the pack sentence a frame came from, 0 when none; migration `00025`) keeps a repeat visit from serving
the same items: stage 1 rejects used keys, sentences and lemmas used >= 2 times, stage 2 allows
lemmas, stage 3 allows sentences then keys oldest-first, and a session is never shorter than
`Count`. It is not a scheduler; weak-feature oversampling and the pure gate in `schedule.go` are
unchanged. Served-but-unanswered keys count as used. The kind is validated in Go (no CHECK).

**Phase 2** ([ADR-087](../DECISIONS.md#adr-087)/[088](../DECISIONS.md#adr-088)/[089](../DECISIONS.md#adr-089), [R26]).
Two more kinds. `match` (`drill/match.go`): 3-5 cue -> form pairs of **one lemma** (pronouns -> forms of one
tense/mood/definiteness; question words -> case forms), reusing `sort`'s `columns`/`tiles`/`parts`
(`Kind.MultiPart`), one review per distinct feature, never Person/Number. `scene` (`drill/scene.go`,
`internal/pictures`): a picture of an object in/on a place with a motion arrow (`Item.Picture`:
`place`, `object`, `relation`, `motion`, alts); choice of the place noun's locative form
(Ine/Ill/Ela, Sup/Sbl/Del), the form read through `internal/morph`, the picture only a cue. Pictures are
embedded SVG served by `GET /api/pictures/:file`. `person` gains a **bare** mode (`bare: true`, no
sentence, cue "(lemma · pronoun)" + mood/tense chip) when a topic has < 30 sentence items. The generator
is **warmed after boot** by a goroutine (`Generator.Warm`, `api.WithDrillWarmup`): the first
`/api/curriculum` went from 3.3 s to 6 ms.

Availability is **proven by building an item**, cached per topic: a topic can pass every
structural test and still produce nothing, because the pack's attested `olvashat` carries no
features at all. Saying "we have not built exercises for this" is a supported outcome.

### 5.6a Answer options — `internal/api/options.go`

`attachOptions` runs after `enrichFromPack` in the review and practice queue handlers (it needs
`Expected` and `Lemma`) and fills `QueueItem.Options` for `cloze`/`produce`. Cloze candidates come
from `morph.Analyzer.FormsOf` (attested only, never the `paradigm` table); produce candidates from
same-POS `lemma` rows by frequency rank. Seed = hash(card, local day). Grading is untouched: the
chosen string is the ordinary `typed` answer through `gradeTyped`; `via` is validated by `checkVia`
and stored nowhere. [ADR-060](../.claude/DECISIONS.md#adr-060).

### 5.7 Replay — `internal/srs/replay.go`

The review log is complete so that replaying it reproduces stored FSRS state **bit for bit**
(fuzz is seeded from review time, reps and difficulty × stability, so even fuzzed due dates
replay). Two things stand on that property:

- **Undo** is "delete the last log row and replay the rest" — in both state spaces, in one
  transaction. No stored-previous-state bookkeeping that can drift.
- The **property test** (`replay_test.go`, 200 randomised trials) that catches any change —
  including an FSRS upgrade — breaking the correspondence.

**Practice answers are reviews** ([ADR-064](../.claude/DECISIONS.md#adr-064)): a counted
`/api/practice/answer` goes through `Engine.Answer` and lands in `review_log` like any other,
so the replay fuzz covers gaps of seconds, minutes and the same day on Review-state cards, and
undo also deletes the `practice_log` row written at the same instant. New cards and «Знаю»
words stay `practice_log`-only. `internal/srs/progress.go` maps a card's stage and stability to
the 0–100 word-progress number carried on `srs.Memory.Progress`
([ADR-070](../.claude/DECISIONS.md#adr-070)) — derived from stored state, display-only.

**Bit for bit is a property of one binary on one CPU architecture.** go-fsrs draws its interval
fuzz from a floating-point generator, and Go fuses multiply-adds on arm64 but not on amd64, so
the same seed draws a different fuzz on each; stability and difficulty differ in their last bit
as well. Nothing is lost by moving `data/` between an amd64 and an arm64 host — the log is the
truth — but an undo there replays to a due date inside the fuzz range of the stored one rather
than onto it, and the one-time repair of [ADR-020](../.claude/DECISIONS.md#adr-020) is
marker-gated, so it does not run again after such a move. For tests: a setup that differs only
by a fuzzed day passes on an arm64 laptop and fails on CI's amd64 runner (`reconcile_test.go`
did exactly that) — pin structural differences, and reproduce CI with `GOARCH=amd64 go test`
under Rosetta.

**A second consumer, since [ADR-040](../.claude/DECISIONS.md#adr-040):** the profile import uses
this property as its integrity check. Every imported card's log is replayed and compared to the
state that arrived with it — a mismatch on the same architecture means the file is damaged and
the transaction rolls back. Across two architectures the fuzz redraws, so `internal/profile`
compares the structural fields exactly and allows stability to differ, reporting a warning that
names the reason. No interchange format could make this check; it is the one thing a full dump
buys over a copied SQLite file.

### 5.8 (removed)

The ear trainer (`internal/hvpt`, HVPT minimal-pair trainer) was removed completely by ADR-084. The
number is kept so section references stay valid.

### 5.9 The daily ledger and the streak — `internal/stats`

`daily_log` rows are written at interaction time; the streak is computed from them with one
rule ([R14]): a day counts when the due queue was cleared AND the stated minutes were reached.
Loop 4's attestation is stored in the same row and deliberately ignored by the streak — it is
signal for the checkpoint diagnostic only. Checkpoints gate the curriculum: a failed
assessment locks its CEFR level and above (resolved in `drill.Resolve`, reason
`gate.locked.checkpoint`) until a retake passes.

**Reading reports time too, since [ADR-044](../.claude/DECISIONS.md#adr-044).** It was the one
loop that wrote nothing, so `active_ms` — one half of `Day.Met` — never moved for an hour with a
text, and the day went unmet while the learner had been working. `POST /api/reading/progress`
adds to `active_ms` and to the new `read_s` column (migration 00020), clamped to
`maxReportSeconds` (60) exactly as listening is. The client is the half that decides what counts:
`composables/useActiveTime.ts` banks a second only while the document is visible AND the learner
interacted inside the idle window, so a tab left open overnight earns nothing. Both halves exist
on purpose — the client is honest, and the clamp means it does not have to be trusted.

`read_s` sits beside `listen_s` rather than being folded into the total because the total is the
one figure a learner cannot act on: «21 минута» does not say whether the reading counted.

**Listening is a mode of the reader ([ADR-079](../.claude/DECISIONS.md#adr-079)).** There is no
Listen screen: `/read/:id?mode=listen` mounts `components/reader/ListenMode.vue`, which keeps the
three passes (`listen_state`) and posts `/api/listen/:id/progress` with the real pass. Plain playback
from the audio bar posts `pass: 0` (`composables/useListenReporter.ts`); in listening mode only
`ListenMode` reports, and `useActiveTime`'s `paused` keeps `read_s` from counting the same seconds, so
`listen_s` (the word-order gate's source) is credited once.

### 5.10 Morpheme-aware diff — `internal/morph/diff.go`

Segment the learner's answer and the target, align morphemes, classify the divergence:
`harmony | case | definiteness | possessor | vowel_length | agreement | spelling`. The **class**,
not the mere fact of being wrong, drives what gets drilled next.

### 5.10b Managed components — `internal/components`

[ADR-061](../.claude/DECISIONS.md#adr-061). The binary can install and run `mt` and `tts` itself.
`components.Manager` (one per `Server`) owns, per id: an install job, a supervised child and an
in-memory state `absent → installing → installed → starting → running → failed | stopped` (the
`managed` object of [API.md](API.md)).

- **Seams.** `Runner` (run-to-completion and long-lived commands), `Prober` (loopback HTTP),
  `DiskInfo` (statfs) and `LookPath` are interfaces; tests drive the whole pipeline on fakes — no
  network, no Python, no model. `ExecRunner` is the one real implementation (own process group
  per child: Unix; on Windows the manager reports itself unavailable).
- **Install** (single-flight per id, 409 otherwise; preflight is synchronous so a refusal reaches
  the button): python ≥ 3.10 with `venv`+`ensurepip` found (cached 30 s) → free-disk check →
  `<data>/components/<id>.installing/` ← embedded sources → `python -m venv` → `pip install`
  (mt: torch from the CPU index first, removed after) with progress counted from pip's
  `Collecting` lines → model preparation (`app.prepare_model()`) → atomic rename → start → `OnInstalled` (sets
  `provider=managed` through `updateConfig`). Any failure removes `.installing/` — and the final
  directory when it came after the rename — and records `errorKey` (+ a redacted tail).
- **Supervision.** The child is `venv/bin/python src/app.py` in its own process group with an
  allowlisted environment (`PATH`, `HOME=<comp>/home`, `LANG`, and the service's own
  `*_HOST=127.0.0.1`/`*_PORT`/`*_MODEL_DIR`; `tts` gets `TTS_VOICES_DIR` instead of a model dir) —
  never the server's. The port comes from
  `127.0.0.1:0` at each start and lives in memory only (an `EADDRINUSE` exit re-picks without
  counting as a crash). Output goes to a 200-line ring buffer and a 1 MiB rotating `run.log`,
  both path-redacted. Crashes restart with exponential backoff (1 s … 30 s); more than 5 in 10 min
  is `failed`. Stop is SIGTERM to the group, SIGKILL after 5 s. `src/` is rewritten from the
  embedded copy before every start.
- **One endpoint resolver.** `Manager.Endpoint(id)` is the only source of a managed port;
  `api.resolveService` turns a `managed` service into an ordinary `local` one for the duration of a
  call, and `mt.New`, the capability probe and the Components rows all take their
  `config.Service` from it. Nothing else knows ports exist; config.yaml never holds one.
- **Lifecycle in `api`.** `api.New` builds the manager and starts `AutoStart` in a goroutine
  after the pack and DB are ready (never blocking boot); `Close` stops the children before the DB
  closes; a Settings change moving a provider off `managed` stops the child, onto it starts an
  installed one (`reconcileManaged`).
- **Sources.** `services/<id>/` is the truth (the Dockerfiles build from it); the copy in
  `internal/components/src/` is what `go:embed` carries. `make sync-components` refreshes it and
  `TestEmbeddedSourcesMatchServices` fails on drift.

**Speech (`tts`, [ADR-079](../.claude/DECISIONS.md#adr-079), amended by [ADR-080](../.claude/DECISIONS.md#adr-080) and [ADR-081](../.claude/DECISIONS.md#adr-081)).** `services/tts/app.py` is a stdlib
`ThreadingHTTPServer` over `piper-tts==1.8.0` (`from piper import PiperVoice`, a separate process: GPL stays
out of the Go binary). The runtime (standalone Python + hash-pinned wheels, `services/tts/vendor/`) and the
voices are **not in the binary**: `internal/components/ttsfetch` downloads them once at Install from the
project repository (single allowlisted host, ref = version tag or `main`, 3 attempts per file, 60 s stall
limit, redirects off-host refused) into a cache, verifies each file against manifests compiled into the binary
(`ttsfetch/data/`, filled by `make sync-components`), unpacks the bundled Python and runs `pip --no-index` from the
cache, then deletes it. Operator overrides `--tts-runtime-dir`, `--voices-dir` (local tree, no download) and
`--tts-base-url` (mirror) are wired through `api.With…`, never a route. Voices resolve `Options.VoicesDir`, then
`<data>/voices`; `Manager.Voices()` lists personas with both `.onnx` and `.onnx.json`. `internal/speech` renders
through the resolved endpoint (`api.speechEndpoint` → `resolveService`, so paused = off): sentence/word
text → sha256 cache key (voice, model hash, style, text) → `<data>/cache/tts/` WAV, with a
single-flight per key, one synthesis at a time against the child, a 30 s deadline and LRU pruning.
`api/handlers_speech.go` is the thin HTTP layer (`GET /api/speech/voices`, `POST /api/speech/tts`,
`GET /api/speech/audio/:file`). A child-side espeak-ng quirk is handled in `app.py`: its data path
buffer is ~160 bytes, so a long venv path is reached through a short symlink in the temp dir.

### 5.11 The guided course — `internal/course`

Sixty-four core units in **three finite tiers** ([ADR-057](../.claude/DECISIONS.md#adr-057)) —
24 basic, 20 intermediate, 20 advanced — shipped in the pack: each names the errand it buys ("I can
register at a GP"), the grammar topics it leans on, and the words to own. It answers the
question the DAG and the miner both leave open — *what do I do today* — for as long as a
learner needs it answered, and then stops. The learner picks their own pace; `month` is an internal
ordering/checkpoint field and is never shown.

Two properties are load-bearing.

**Completion is derived, never stored.** `Syllabus.Resolve` takes an `inPlay(lemma)` predicate
and a unit is `done` when every one of its words is in that learner's `lemma_state` as
`learning` or `known`. `course_progress` records enrolment and the counts an enrolment produced;
there is no completion column, and adding one would let the plan screen disagree with the deck.
The join lives in `api.Server.inPlaySet` because the two tables are in two databases; it
queries the pack in chunks of 500 and **returns** its errors — an empty set would read as
"nothing is in play" and reset every unit.

**"Next" follows enrolment, not the deck** ([ADR-048](../.claude/DECISIONS.md#adr-048)).
`plan.current` (JSON name kept; the learner-facing word is «следующий») is the first unit that
is enrolled and not `done`; failing that, the first unit neither enrolled nor `done`. Words added
from the reader still count toward `done` — that is a fact about the deck — but they can no
longer pull "next" away from a unit the learner started.

**Tiers and tracks** ([ADR-050](../.claude/DECISIONS.md#adr-050), [ADR-057](../.claude/DECISIONS.md#adr-057)).
`course_unit.tier` is `basic` | `intermediate` | `advanced` (default `basic` for an older pack).
`course_unit.track` is `core` (the 64-unit path, ~3 100 words) or `theme` (twelve optional side units:
colours, the body, the weather …; tier `basic`). `Resolve` computes `done`/`ahead` and `enrolled` for every unit the same way, but
**only core units** are considered for `plan.current`, counted in `plan.total`/`plan.completed`,
or required for `handedOver`. A learner can finish every theme and still be on unit 9, or finish
the path with all twelve themes untouched and be handed over. Still no stored completion flag.

**`learned` is not `done`** ([ADR-057](../.claude/DECISIONS.md#adr-057)). `done` says every word is *in
the deck*, which is true the moment a unit is enrolled, so it must not be shown as «пройден».
`Syllabus.ResolveCounted` also takes a `counted(lemma)` predicate and sets `UnitState.Learned`: how
many of the unit's words are **counted lemmas** — the same set `/api/stats/level` uses
(`Server.countedLemmas`: status `known`, or a graduated Review-state card whose retrievability is at
least `mining.knownThreshold`; suspended and trashed excluded) and its 30 s per-user cache.
`Plan.Totals()` sums the core units (themes excluded) into `{words, inDeck, learned, perTier}`.
Both are derived at request time; nothing is stored. `Resolve` (no predicate) leaves `Learned` 0.

**`settled` is the soft gate's measure** ([ADR-058](../.claude/DECISIONS.md#adr-058)). A unit's word is
*settled* when its lemma is `known`, or its strongest non-suspended, non-trashed card is `mature`
(`srs.StageOf`: Review state, interval >= `srs.MatureDays` = 21 days — the Words list's own split).
`Server.countedAndSettled` fills both sets in the one card scan and the one 30 s per-user cache
(`countedLemmas`), so answering a card drops both. `UnitState.Settled` is a subset of `WordsInPlay`;
`Totals` and `perTier` carry it; `course.UnlockShare` (0.70) and `srs.MatureDays` travel as
`unlock` on `GET /api/course`. Nothing is stored and nothing server-side refuses a unit: the client
draws the unit after one under 70% settled as closed, and opening it is one tap.

**The hand-off is the design.** `plan.handedOver` goes true when the last core unit is done, and the
app stops prescribing vocabulary in favour of the pack's `resource` catalogue. A course that
never ends produces a learner who can only read material made for them
([R11](../.claude/research/11-extensive-reading.md)).

Enrolling a unit builds one **sentence** note per word — shortest attested sentence containing
that lemma, so a first encounter is not also a parsing exercise — and marks the lemma
`learning`. A word the pack has no attested sentence for is **skipped and named**, not turned
into a bare-word card ([R16 §8](../.claude/research/16-debunked.md)).

### 5.12 The estimated level and text coverage — `internal/stats/level.go`

A measured estimate with a stated method ([ADR-047](../.claude/DECISIONS.md#adr-047)); computed
per request by `stats.EstimateLevel` (pure) from inputs `api/handlers_stats_level.go` gathers,
never stored. **A lemma counts** when it is `known`, or has a graduated card (FSRS state Review)
whose retrievability is at least `mining.knownThreshold`; words on their learning steps do not,
and a word that decays stops counting, so the figures can go down.

- **Coverage** = Σ `freq_pm` of counted lemmas ÷ Σ `freq_pm` of every frequency-ranked pack lemma:
  the share of everyday running text made of words you count.
- **Band reached** (A1–C1, by the pack's frequency-derived `lemma.cefr`): counted share ≥ 0.80
  **and** at least half of the band's *drillable* topics are `interleaved`/`mastered` (a band with
  none passes) **and** the band is not in `BlockedLevels` (a failed checkpoint). Rule-card-only
  topics never hold a band back.
- **Label**: the working band is the first measurable band not reached; sublevel =
  `1 + floor(min(share/0.8, 0.999) × 3)`, so "A2.2". Vocabulary done but grammar missing stays
  at `.3` (`bands[i].grammarReady` lets the screen name grammar); `cappedBy` names the checkpoint
  behind the lowest blocked level. **Confidence** is `low` below 100 counted lemmas, else
  `estimate` — never "high": there is no exam behind it.
- Band sizes and the frequency total are read once from the read-only pack and cached per boot.
  The constants (`LevelBandTarget`, `LevelGrammarShare`, `LevelLowDataLemmas`) live in `stats`.

The same change moved the lemma-curve reference lines (`lemmas.targets`) out of a literal in
`handleOverview` and onto `stats.Specs` (`stats.LemmaTargets`), so the milestone numbers live
once.

---

## 6. Request flows worth knowing

**Answering a review card**
```
POST /api/review/answer
  → srs.Grade(card, rating)                    // FSRS-6 next state
  → morph.Diff(answer, target)                 // if typed
  → srs.EmitFeatureReviews(item.requiredFeats) // second state space
  → db tx: card + review_log + morph_state[]   // one transaction, all or nothing
  → drill.MaybeEnqueueFromError(errorClass)
  → respond with next card prefetched
```

**Ingesting a text**
```
POST /api/texts
  → mining.Extract(source)          // readability / srt / epub parse
  → morph.Tokenize + Lookup         // pack lookup, sidecar if available
  → persist text + text_token
  → stats.Coverage(text, user)      // lemma + element
  → mining.Score(sentences)         // n+1 rail
```

**Answering a drill item**
```
POST /api/drill/answer  {itemId, answer, durationMs}
  → drill.Pending.Take(itemID)          // the server held the expected answer
  → morph.DiffForms | option compare    // typed vs choice
  → srs.RequiredFeatures(item.feats)    // only what the item tested
  → drill.Fold(progress, servedPhase)   // the window the answer belongs in
  → drill.Evaluate(progress, gate)      // pure: the phase and the reason for it
  → db tx: feature_review[] + morph_state[] + drill_attempt + topic_progress
  → drill.FromError(class, feature)     // what to practise next, or "a drill won't fix this"
```

**Capability probing**
```
GET /api/capabilities
  → parallel HEAD/health to tts, asr, llm, mt endpoints, 2s timeout
  → {name, configured, reachable, latency_ms, detail}
  → cached 30s; UI renders capability dots and degrades features
```

---

## 7. Where to make a change

| I want to… | Go here |
|---|---|
| Change how intervals are computed | You don't. `internal/srs/scheduler.go` wraps FSRS unmodified — see [ADR-003](../.claude/DECISIONS.md#adr-003). Storage must round-trip the WHOLE `CardState`, `remaining_steps` included: dropping a field re-breaks the learning steps ([ADR-020](../.claude/DECISIONS.md#adr-020)) |
| Change what a review number means | `internal/srs/breakdown.go` — the ONE source every screen reads ([ADR-021](../.claude/DECISIONS.md#adr-021)). Never hand a screen a raw card count |
| Split or filter the review queue | `internal/srs/scope.go` (the `Scope` filter), `queue.go`, `handlers_review.go` — and remember the daily new cap is GLOBAL. A per-text slice goes through `note_origin` and `text:<id>` ([ADR-022](../.claude/DECISIONS.md#adr-022)) |
| Hide a word from the queue without deleting it | `internal/srs/trash.go` + `handlers_trash.go`. `Scope.filter()` already excludes `note.trashed_at` for every normal scope, and `srs.NotTrashed` is for the queries that build their own `WHERE`. Practice may draw from `scope=trash`; the review queue must not ([ADR-025](../.claude/DECISIONS.md#adr-025)) |
| Change the ORDER cards are served in | `spreadSentences` in `internal/srs/queue.go`, applied after every trim so it changes the order and never the selection. A queue with no repeated sentence must come back untouched. The learner's `order=random` is `shuffleDayStable` — a per-card hash, stable for the day, applied after the cap and before the spread ([ADR-026](../.claude/DECISIONS.md#adr-026)) |
| Change what a card says about its own memory | `internal/srs/memory.go` (`Memory`, `StageOf`, `AttachMemory`). Figures are computed by the library or read from `review_log`; add nothing that goes up on its own ([R18](../.claude/research/18-sessions-and-progress.md)) |
| Change the size of a review set, or what ends one | `web-ui/src/lib/sets.ts` and `stores/review.ts`. Sets are the client's presentation of the served queue; the server, `Breakdowns` and the streak know nothing about them ([ADR-026](../.claude/DECISIONS.md#adr-026)) |
| Change what the learner chooses before a sitting — pile, set size, order, a practice round's shape | `web-ui/src/views/ReviewStartView.vue` (`/review`). The card at `/review/session` takes its intent from the query (`?scope=`, `?practice=`) and starts nothing on its own ([ADR-028](../.claude/DECISIONS.md#adr-028)) |
| Change what the grammar tutor is told, reads or may do | `internal/tutor` — `prompts/` (the system text), `prompt.go` (order and budgets), `retrieve.go`, `infer.go` (which lesson a free chat's question is about), `store.go` (threads), `kb/` (the corpus, `make tutor-kb` for the generated half); `handlers_tutor.go` gathers the input and builds the topic index. It must keep explaining and never minting — [`TUTOR.md`](TUTOR.md), [ADR-027](../.claude/DECISIONS.md#adr-027), [ADR-029](../.claude/DECISIONS.md#adr-029). The chat's controls are [ADR-031](../.claude/DECISIONS.md#adr-031): `POST /api/tutor/:id/stop` cancels the flight's context, `replace` on a question truncates and re-asks, and every answer stores the stream's `usage` plus the window Ollama reports on `/api/ps` (`prompt_tokens`, `answer_tokens`, `context_tokens`) for the context meter |
| Change what a practice answer records | `internal/api/handlers_practice.go` + `internal/srs/practice.go` — a counted answer MUST go through `Engine.Answer` (one `review_log` row, same instant as `practice_log`); new/«Знаю» stay log-only ([ADR-064](../.claude/DECISIONS.md#adr-064)) |
| Change which sentences a ready-made reading set holds, or its level | `langpack/pipeline/reading_sets.py` (constants at the top), then `make refresh-curriculum` + `make starter`. The API side is `handlers_library_sets.go`; an import goes through `Server.ingestText`, the same path as a paste ([ADR-056](../.claude/DECISIONS.md#adr-056)). Never write a set's Hungarian by hand |
| Judge a text's difficulty | `internal/mining/level.go` (`EstimateLevel`, pure) + `levelInputs` in `handlers_texts.go`; the LLM second opinion and manual override in `handlers_level.go` ([ADR-023](../.claude/DECISIONS.md#adr-023)). The band table is the pack's `lemma.cefr` — do not fork a third one |
| Browse the learner's words | `internal/api/handlers_words.go` — status from `lemma_state`, memory figures derived from the CARDS (lemma_state's FSRS columns are dormant) |
| Export or import a whole profile | `internal/profile` — the table manifest (with its coverage test), column discovery via `PRAGMA table_info`, id remapping, and the replay check; `handlers_profile.go` streams and spools. Import REPLACES, in one transaction, for the acting user only. Secrets are omitted. [ADR-040](../.claude/DECISIONS.md#adr-040) |
| Ask a model for a dictionary entry | `handlers_ai_entry.go` — deliberately NOT a tutor route, because the tutor mints nothing and a test proves it. The prompt is `.claude/prompts/word-entry.md`; the guardrail is `tutor.Backticked`/`Unattested`/`wordExists`, applied to unbackticked tokens too. [ADR-042](../.claude/DECISIONS.md#adr-042) |
| Call the configured language model | `internal/llm` (OpenAI-compatible chat, key via the `llmKey` secret; `Chat` for one completion, `Stream` for a streamed one). Prompts live versioned in `.claude/prompts/` — or, for the tutor, embedded from `internal/tutor/prompts/` with the note in `.claude/prompts/` beside it — never as ad-hoc Go strings |
| Change what a typed answer is graded against | `expectedAnswer` in `internal/api/handlers_review.go`, and [R12] |
| Change what gets scheduled | `internal/srs/directions.go`, `emit.go` |
| Change how sentences are chosen | `internal/mining/score.go` + `mining:` in `config.yaml` |
| Add a grammar topic | `langpack/pipeline/curriculum.py`, then rebuild the pack |
| Change the blocked→interleaved gate | `internal/drill/schedule.go` + `drill:` in `config.yaml` |
| Change what unlocks what | `langpack/pipeline/curriculum.py` (the DAG) + `internal/drill/resolve.go` (how it is walked) |
| Add an exercise type | a generator in `internal/drill/generate.go`, a `Kind`, and a branch in `web-ui/src/components/grammar/DrillItem.vue` |
| Find the surface form of a paradigm cell | `internal/morph/forms.go` — **never** the pack's `paradigm` table, which is generator-only |
| Change what counts as a streak day | `internal/stats/streak.go` (`Day.Met`) |
| Add a checkpoint criterion | `internal/stats/checkpoint.go` (`Specs`) + both locale files |
| Change a course unit's words or its goal | `langpack/pipeline/course_mN.py` (one module per month), then rebuild the pack. Never in Go — the syllabus is pack content |
| Change what makes a unit done, or what enrolment creates | `internal/course/course.go` (`Resolve`) and `internal/api/handlers_course.go` (`noteForWord`). Completion stays **derived from the deck** |
| Change how the course is drawn (the road, node states, unit panel, «Из чтения» card) | `web-ui/src/views/TodayView.vue`, `components/roadmap/*`, `components/plan/UnitDetail.vue`. There is no Plan route: `/plan` redirects to `/` (`?unit=` opens that node) |
| Add or drop a hand-off resource | `langpack/pipeline/resources.py`, then rebuild the pack |
| Change what the binary ships with | `langpack/pipeline/starter.py` + `make starter`; the artefact is embedded by `internal/lang/starter.go` |
| Add an API endpoint | `internal/api/handlers_*.go`, DTO in `dto.go`, mirror in `web-ui/src/types/`, document in [`API.md`](API.md) |
| Change how sentences are translated | `services/mt/app.py` (the model) and `internal/mt` (the client). Add a target language in `internal/mt`'s `flores` map **and** the sidecar's `SUPPORTED_TARGETS` |
| Change what the translator's status row says | `services/mt/app.py` (`_report`), `internal/mt`'s `Status`, `handlers_mt.go`, and the block in `SettingsView.vue`. The capability probe is deliberately **not** involved: it flattens a downloading service's 503 into "unreachable" ([ADR-015](../.claude/DECISIONS.md#adr-015)) |
| Change the learner's own dictionary | `handlers_glosses.go` + migration `00009_user_gloss.sql`. `source` must survive the round trip: a machine gloss stays labelled and stays off cards until accepted ([ADR-014](../.claude/DECISIONS.md#adr-014)) |
| Name a morphological feature | `langpack/pipeline/features.py`, then `make refresh-curriculum` **and** `make starter`. Never in the UI — a feature label is a fact about the language and versions with the pack. Only the FAMILY names (`Падежи`, `Время`) live in `vue-i18n`, because they name a category rather than a feature |
| Add an optional service | a `Service` field in `internal/config`, a line in `clone.go`, the probe map in `handlers_capabilities.go`, `serviceField`, `settingsDTO`, `SERVICE_NAMES` in `SettingsView.vue`, and `capabilities.<name>` in **both** locales |
| Change the schema | new `internal/db/migrations/NNNNN_name.sql`; never edit an applied one |
| Add a language | out of scope for v1 — the pack schema is language-agnostic but the curriculum is not |

---

## 8. Frontend

Vue 3 `<script setup>`, Pinia, vue-router, Tailwind v4, shadcn-vue (Reka UI), `@lucide/vue`
(**not** `lucide-vue-next`), `vue-i18n`, `vite-plugin-pwa`.

- Stores: `auth`, `settings`, `ui`, `capabilities`, `review`, `curriculum`, `milestone`,
  `deck`, `features`, `speech`. The review store deals the served queue into **sets**
  (`lib/sets.ts` holds the per-device size and order) and fetches the list again at every set
  boundary — that refresh, not a client-side retry list, is how a missed card comes back once
  the `nextDue` the server returned has elapsed.
  Everything else fetches through `src/api/index.ts` inside the view that needs it — a store
  exists where state outlives a screen, not as a reflex.
- The grammar screen's keyboard map lives in `components/grammar/DrillItem.vue` on a **window**
  listener. A choice item focuses nothing — focusing an answer button would visually nominate an
  answer — so a handler bound to the component root never fires.
- `src/types/` mirrors `backend/internal/api/dto.go` (camelCase). Keep them in sync when shapes
  change.
- Router guards gate setup / login / role — **UX only**. The API enforces roles independently.
- Offline: **planned, not shipped.** Nothing is precached in v1.0; the review queue needs the
  server (UX.md §13).

Screens, keyboard map and colour semantics: [`UX.md`](UX.md).
