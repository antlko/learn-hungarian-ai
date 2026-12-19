# Changelog

All notable changes to tanulom. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/);
the project uses [semantic versioning](https://semver.org/). Every design decision behind an entry
is an ADR in [`.claude/DECISIONS.md`](.claude/DECISIONS.md), and every pedagogical claim traces to a
note in [`.claude/research/`](.claude/research/README.md).

## [1.20.1] — 2026-12-19 — Build fix

### Fixed
- **CI and the Docker image build failed** since 1.19.0: the class dialog had a prop and a local value both called `kind` (ESLint `vue/no-dupe-keys`). The prop is now `initialKind`. No change for the learner; v1.20.0 has the same features but no image.

## [1.20.0] — 2026-12-19 — Solo and coloured classes

### Changed
- **«Самостоятельное» is now «Соло»** (English: "Solo") everywhere in «Занятия».
- **The calendar colours a class by its format:** individual teal, group paprika, solo green. A held class is a solid fill, a planned one a light tint, so the status is still readable.

## [1.19.0] — 2026-12-18 — Self-study and grammar time

### Added
- **«Самостоятельное» — log time you studied on your own.** A third format in «Занятия» next to individual and group, plus a «Записать самостоятельное» button on the page. Pick the date and the length; on today the start time is set so the entry ends now and counts at once. It goes into «Всего занимался», the streak and the stars like any class, and leaves them if deleted. Migration 00030 widens the `kind` check.
- **Time on a grammar lesson now counts.** While a topic's lesson is open, the minutes go into the day (`POST /api/grammar/time`, ADR-105). Only while the tab is visible and you are doing something: after 2 minutes without a scroll, click or key the clock stops, and every report is capped at 60 s on the server, so a tab left open adds almost nothing. The exercises are not counted here — each answer already reports its own time.

## [1.18.0] — 2026-12-17 — Classes count by themselves

### Changed
- **A finished class counts on its own.** No more «Состоялось / Пропущено»: once a class's time has passed it is held, and its minutes go into «Всего занимался», the streak and the stars. If a class did not happen, delete it from the calendar. Old «skipped» classes stay on the calendar with 0 minutes.

## [1.17.0] — 2026-12-17 — All time worked

### Added
- **«Всего занимался» — all the time you have worked, ever,** on Today (the statistics column) and on Progress (the tiles). One phrase («45 мин», «12 ч 30 мин», «3 дн 4 ч») and, under it, the number of days you studied. It is the same measured time that the streak and the stars count — reviews, practice, listening, reading and writing — summed over the whole history, not just the last 90 days. A plain accumulation: no goal, nothing to reach. `GET /api/stats/overview` carries it as `totals {activeMs, activeDays}`.

## [1.16.0] — 2026-12-17 — Grammar that explains itself; lessons with a teacher

### Changed
- **All 33 grammar lessons rewritten (ru + en).** Every suffix now says what it means, the question it answers, when it is used and when it is not, how common it is (every day / mostly written / recognise only), the mistake a Russian speaker typically makes, and shows an example with a gloss. New: what `-ban/-ben`, `-nak/-nek`, `-tól/-hoz` mean and how to choose `-ban` vs `-on` (a 3×3 grid with the where/to/from questions); why Hungarian has no prepositions; the `-ik` verbs and the irregular present and past (jöttél, ivott, aludt); `-nk/-unk` and the j in `-ja/-juk`; kérem vs kérek; collective numerals (negyvenen), `-kor/-ig/-ra` on numbers (kettőig, órakor), ordinals in a case (másodiknak); sok/kevés with the accusative (sokat); the oddly formed nouns (tó→tavak, idő→időt, fiú→fiút).
- **Errors fixed in the old text**, among them: vowel-harmony rounding follows the last vowel (ünnepen, not ünnepön), `ti` is the informal plural «вы», «negyed négy» is 3:15, «Pétert látom» (a name is definite), the `-tt-` rule of the past tense, `mint` + case, and the claim that `-vá` is unlike `-val`.
- Each lesson opens with a **«Запомнить» callout** holding the one-sentence key rule. A lesson block starting with `> ` renders as that callout.

### Added
- **Lessons reach every install on deploy** (ADR-103). Lesson prose is exported to `backend/internal/curriculum/lessons.json`, embedded in the binary and laid over the pack's text, so a new image updates the lessons of existing installs without `make refresh-curriculum` or `make starter`. After editing `lessons.py` run `make lessons`; a test fails if you forget. The AI tutor reads the same text.
- **«Занятия» — a schedule of live lessons with a teacher** (ADR-104). A month calendar where you mark a class (date, start time, planned length, individual or group), then mark it held or skipped, correct the real length by hand, and write what you studied. «Что повторить» suggests up to five app grammar topics from your notes, linking to the lessons: by your configured model when there is one, otherwise by keywords, and always labelled. Codes are checked against the real curriculum; nothing is minted, nothing touches the schedule of reviews. The hours you enter stay on this screen: they do not count towards the streak or the stars. Classes are part of the profile export (`class_session`, migration 00028). Endpoints: `GET/POST /api/classes`, `GET/PATCH/DELETE /api/classes/:id`, `POST /api/classes/:id/suggest`.

## [1.15.0] — 2026-12-17 — Review without new words

### Added
- **A «Новые слова» switch in the review settings** («Настроить»), on by default. Off keeps new words out of the queue on this device: you review only what you already study. The daily new-word limit is not spent and the schedule is untouched; words you have already started still get their next exercises. The queue endpoint takes `?new=0` for it. When nothing else is due, the start screen says new words are off instead of blaming the daily limit.

## [1.14.1] — 2026-12-16 — Stars in the header

### Added
- **A stars chip in the topbar** (ADR-102), on every screen: today's three stars as filled or outline shapes. Click it for a small look at your stars: the total, minutes to the next star today, the last 14 days as bars with the stars of each day, and the thresholds (15 · 53 · 90 min at the defaults). On phones the panel spans the screen width.

## [1.14.0] — 2026-12-16 — The streak counts 15 minutes; daily stars; reading and writing time

### Changed
- **A day counts for the streak at 15 minutes of work** (ADR-102, supersedes the «queue cleared» half of ADR-044). New setting «Минут для серии» (`review.streakMinutes`, default 15). The due queue no longer decides the streak. Past days are re-read by the new rule, so a day with 15+ minutes and a left-over queue now counts.
- **Your daily goal (default 90 min) is the top of the day, not the price of the streak.**

### Added
- **Daily stars**: 1★ at 15 minutes (the day counts), 3★ at your daily goal, 2★ halfway between (53 min at the defaults). They show on the Today «Серия» card, in the streak popover and week cells, and on Progress with a total.
- **Writing («Письмо») time now counts** toward the day's minutes (`POST /api/writing/time`, active minutes only).

### Fixed
- **Reading and writing count while the text is open** and the tab is visible: the idle window is 5 minutes instead of 1, and a report is still capped at 60 s.
- **Review no longer starts speaking the next round on its own** after a set finishes: the queue refreshing under the summary used to trigger autoplay.

## [1.13.1] — 2026-12-16 — No «новое» on the next exercise of a word you already learn

### Fixed
- **The stage chip no longer says «новое» on an unanswered card of a word you have already started** (ADR-101). Translation, sentence and listening are stages of one word, so such a card reads «учу». A word you have not answered at all still reads «новое».

## [1.13.0] — 2026-12-16 — Dictation accepts a missing accent; the daily new limit counts words

### Fixed
- **«Написание» (listening dictation) accepts an answer without diacritics** when «Принимать ответ без диакритики» is on (ADR-100, amends ADR-090). `varos` for `város` used to be marked wrong and restart the step because that direction was exempt; it now passes at Good with the missing mark underlined. The review verdict and the tutor's explanation agree.
- **The daily new-word limit was spent by the second exercise of words you already learn.** The first listening card of a word started yesterday counted as «новое», took budget and pushed truly new words out (ADR-101, amends ADR-016/099).

### Changed
- **The new limit counts words, not cards.** Translation, sentence and listening are stages of one word: the next exercise of a started word costs no budget, comes after the new words, and carries no «новое» badge. «Новых» on the review start screen, Today and the pool counts include only words you have not answered yet. The session can be longer than that figure by those exercises (at most one per word per day).

## [1.12.1] — 2026-12-11 — One figure on the review screen; a known word is not added again from a text

### Changed
- **The review start screen shows one figure per pile**: due plus new, the same number as on the tab, with the split underneath («N пора повторить · M новых»). It used to show «0 к повторению» next to «30 новых» while the tab said 30. The review screen opens on the tab you used last (per device).
- **«новое предложение» instead of «новое»** on a new card whose word you have already reviewed on another card (ADR-099). Scheduling and the daily new-card budget are unchanged; only the label says what is actually new.

### Fixed
- **A word marked «Знаю» is no longer added to cards from a text** (ADR-099). The reader's «В карточки» is disabled with a reason, and `POST /api/notes` answers 409 without writing anything. Re-adding a sentence that already exists (a trashed note) still restores it.

## [1.12.0] — 2026-12-11 — Words are part of the review; the review screen remembers its tab

### Changed
- **«Всё» now includes word cards** (ADR-098, supersedes point 2 of ADR-095). The number on the «Повторение» badge, «К повторению» and the streak's «queue cleared» count sentence cards and word cards together; «План», «Тексты» and «Слова» stay filters of that one pile. The daily new-card limit is still one global budget, not a separate one for words. Free practice on «Всё» can now deal met words too.
- The review start screen opens on the tab you used last (per device) instead of always on «Слова» / «Всё».
- The «waiting for the daily limit» message says «new-card limit», which is what it is.

## [1.11.0] — 2026-12-10 — Practice by course unit; practice deals only words you have met

### Added
- **Practice and review for one course unit** (ADR-097). The unit page has «Тренировка» and «Повторение» buttons that work on that unit's words only (`?scope=unit:<code>` on the review and practice queues). It is a filter, not a scheduler: the daily new-word limit stays global. Words of the unit that came into the deck from the reader or «Мои слова» are not included.
- When the words pile has cards but today's new-word limit is spent, the review start screen now says how many are waiting and that they appear tomorrow (it used to say «Карточек со словами пока нет»).

### Changed
- **Practice deals only words that have already appeared.** A round used to be topped up with never-shown cards after the seen ones; now it is made of met words only, and an empty pool reads as «nothing to practise yet». The «Знаю» pile is the exception, since those words may never have appeared.

## [1.10.0] — 2026-12-10 — Exam preparation; word-only review; learn words in plain form

### Added
- **«Экзамен» — exam preparation** (ADR-096). A new sidebar section with a countdown to `curriculum.examDate` (also a calm card on Today), two tracks and a «draw a ticket» mock.
  - **Language (B1/B2)**: 20 oral-exam tickets (family, home, daily life, city, shopping, food, health, travel, work, study, hobby, sport, weather, environment, holidays, media, culture, friends, plans, services). Each has 8 examiner questions, 24 words and 10 phrases with examples, a model answer for B1 and for B2 with an outline, and tips. A four-step memorising ladder (read and listen → key words hidden → outline only → from memory), flip cards for words, and a question drill.
  - **Cultural knowledge exam** (Magyar kulturális ismereti vizsga): the 6 topics of the official study guide (BFKH, 2026-07) as flip-card facts, terms, a timeline and a 16–24 question quiz with explanations per topic; a mock of 12 questions (2 per topic) with a timer.
  - Per-user progress (`exam_progress`, migration 00027, included in the profile export/import). No cards, no FSRS, no scores or levels. Exam figures that could not be confirmed from an official page (durations, number of questions, pass mark) are labelled «не подтверждено». The model answers were written for the app and have not been checked by a native speaker; this is stated on the screen.
- **Words-only review** (ADR-095). A «Слова» pile on the review start screen: one card per word in dictionary form (Hungarian → Russian, and Russian → Hungarian typed), real FSRS reviews, no morphology writes. «Сделать карточки из моих слов» adds a card for every word you already learn (never «Знаю»); a single word can be added from a sentence card's answer («В карточки слов»).
- **«Учить слова в обычной форме»**: a per-device setting under «Настроить» that makes a plain review open the words pile. On a word card, «Разобрать слово» gives, on demand and labelled with the model, the meanings, three examples and the other forms (`POST /api/words/:form/entry?detail=full`, prompt `word-entry` v3); nothing is saved unless you press save.

### Changed
- The streak's «queue cleared» now also counts due word cards.
- `docs/PEDAGOGY.md`: the exam countdown is now actually shown (Exam screen and Today).

## [1.9.0] — 2026-12-09 — Review: a word typed without marks is not a mistake; why progress moved; «New first» order

### Fixed
- **«+0» forever on words typed without diacritics.** With «accept answers without diacritics» on, `onnel` for `önnel` was accepted but rated Hard, and Hard never advances a learning step, so the word sat on «step 1 of 2» (6%) at every visit. An accepted answer without marks is now rated Good (never Easy; the `spell` direction is still exempt), for the card and for the features it required (ADR-090, R27). A hint still gives Hard, and a slow correct answer is no longer demoted to Hard.
- **An accepted answer was drawn as a mistake** (red typed word, «нужно» row, an error note). It now shows the green «Верно» with the full spelling, and the note names the mark correctly: ö/ü against o/u are different sounds, á é í ó ő ú ű are long vowels.

### Added
- **Every answer explains itself** (ADR-091). `AnswerResponse.explain`: the stored rating and its reason, progress before and after, the learning step, the exact next due time and the approximate date of the next milestone (20 / 70 / 100, dry-run, dates only, no invented «N answers to go»). The panel stays until the next card; a zero change always says why and what to do next.
- **Review order «New first»** (ADR-092, amends ADR-026): four new words, then one that is back in a learning step (or the oldest due review). Opt-in per device; the default stays «by due date», counts, burial and the daily new budget are unchanged. The mix holds at the start of the queue, because every new word still returns twice more the same day.
- **«Words without marks»** on Progress: words whose latest typed answer was accepted without the marks, with the full spelling (`GET /api/stats/spelling`, ADR-094). A word leaves the list once typed correctly.
- **«Hard word» label** on a card with 8 or more lapses (ADR-093, R28): a label and two suggestions, no auto-suspend, no scheduling change.

### Changed
- The progress bar is labelled by direction, and the inspector says «best card» instead of implying a word-level score. `review_log.grade_reason` (migration 00026) is additive and nullable: old rows stay as they are and still replay bit-for-bit; ratings are stored, never re-derived. ADR-070's step text is corrected (learning steps are 1 and 10 minutes, relearning 10).

## [1.8.2] — 2026-12-07 — Unit words: learning vs not met yet; close the word in the reader

### Added
- **The unit page's word list says which words are already being learned.** A green check means the word has been met in an exercise (at least one review, or «Знаю»); a dot means it is in the deck but has not come up yet; an empty circle is not in the deck; dashed is no real example. `GET /api/course` gains `plan.units[].started` (derived per request, display only; no scheduling effect).
- **A close button on the word panel in the reader** (desktop). The phone sheet already had its own.

## [1.8.1] — 2026-11-21 — «Письмо»: mistakes on demand, delete a piece

### Added
- **Delete a piece of writing from the list**: every card has a trash button with an inline two-step confirm that says its checks go with it and that it cannot be undone (it reverts after ~5 s). In the editor the delete button moved from the very bottom to the title row.

### Changed
- **The check result is the text, not a column of mistakes** (UX §7.4). Marked mistakes stay in the text; tapping one opens just that mistake: «quote → fix», hint, why, rule, example and topic link. On a desktop it is a sticky panel on the right that never stretches the page; on a phone it is a bottom sheet that leaves the text visible. «3 of 16», Prev/Next, ←/→ and j/k, Esc.
- A summary strip with the model's note and mistake counts by type; tapping a type shows only those marks. The full list is a collapsed «All mistakes» disclosure with one-line rows; a mistake the server could not find in the text is marked and still selectable. Two mistakes on one word are reached by pressing it again.
- The corrected text is a tab («Ваш текст» | «Исправленный», with Copy and Listen) at the top instead of below the list. Strengths and recommended words are collapsed disclosures.
- With a check on screen the editor is folded under «Edit the text»; typing, autosave and re-checking work as before. On a phone the type chips are one swipeable row and the summary is two lines with «Show more», so the text is on the first screen.
- The mistake hint is no longer hidden behind a reveal: the fix is always visible. Check history buttons are at least 44 px on touch widths.

## [1.8.0] — 2026-11-21 — Grammar: varied exercises, pictures, matching; resizable sidebar

### Added
- **Five new grammar exercise kinds** (ADR-086, ADR-088, ADR-089; R25, R26). Every answer is an attested form from the pack; nothing is generated, and a picture never decides what is correct.
  - **`person`**: put a verb into the form for a pronoun, in a real sentence, with a cue like «(tanul · te)». When a topic has too few sentences, a sentence-less cue («lemma · pronoun» plus the mood or tense) tops it up. A right verb in the wrong person gets its own hint and does not penalise the tense.
  - **`qword`**: pick the question word (hol / hova / honnan, mit/kit, kinek, mivel/kivel) for the highlighted word of a real sentence.
  - **`sort`**: tap words into suffix columns (-ban / -ben, -ra / -re, …). Touch-first, fully usable from the keyboard.
  - **`match`**: pair pronouns, or question words, with the forms of one lemma.
  - **`scene`**: an object in, on or at a place, with a drawn picture and an arrow for «into» and «out of». You pick the right form of the place noun for «Где? / Куда? / Откуда?».
  - The sort, match and scene boards grade each feature once per item, never per tile; a tap counts at most Good.
- **More examples in lessons**: real sentences with the focus word marked and the pack's translation, loaded lazily, with a «More examples» button (`GET /api/grammar/topics/:code/examples`). Features without a surface ending show none.
- **Cloze shows the base form in brackets** after the gap, like a textbook.
- **Pictures** (ADR-089): 127 object pictures (Noto Emoji, Apache-2.0) and 10 original place drawings, embedded in the binary and served sanitised at `GET /api/pictures/:id.svg`. No network is needed. `NOTICE` and `THIRD_PARTY_LICENSES/` added, and a credits line at the bottom of Settings.
- **Resizable sidebar**: drag its right edge (176–360 px, remembered per device); pull it narrow to fold it into the icon rail, click the edge to toggle, double-click to reset, arrow keys when the edge is focused. The pin/unpin button moved into the sidebar header.

### Changed
- **Repeated practice no longer repeats items**: a per-user, per-topic filter built from the attempt history keeps sentences and words fresh, relaxing only when a topic's pool is genuinely small (ADR-086). The kind of exercise now rotates between sessions instead of always starting with the same one.
- **The language pack now tags imperative forms** (ADR-087): Wiktionary's «subjunctive» becomes `Mood=Imp`, and a page with several senses keeps all of them (`olvassuk` is both indicative and imperative). The imperative topic gets exercises (0 → ~500 items on 55 verbs in the starter), and conditional gets more material. About 1 300 verb-form rows were re-tagged; lemma and sentence ids did not, so your cards are untouched.
- Reader and shell: the audio bar sits flush under the top bar on phones and its fields are laid out in a grid; only the words are highlighted while a text is read aloud; the AI-translation labels are shorter and the «nobody checked this» note is gone; the sidebar opens more smoothly on hover.
- Speaker buttons are at least 44 px high on phones.
- The first `/api/curriculum` after boot is fast: drill caches warm up in the background (3.3 s → milliseconds).

### Fixed
- The AI-teacher button label was overwritten by a duplicate locale key.
- A correct typed answer no longer shows a red "you / needed" diff.
- The Exercises tab fetched its first set twice, burning a rotation slot.

### Database and upgrading
- Migration `00025_drill_attempt_keys.sql` rebuilds `drill_attempt` (adds `item_key` and `corpus_sentence`, drops the `kind` CHECK; every row survives). An export from this version cannot be imported by an older binary if it contains the new exercise kinds.
- **Existing deployments get the new pack from the app**: pull the new image, then Settings → Components → «Install the full dictionary», then restart. The embedded starter only matters for fresh installs. The installer keeps **no backup** of the old pack; copy `data/langpack-hu-v1.sqlite` first. The new release file is pinned by sha256 in the binary, so push the repository before you deploy the image.
- Not built yet: exercises by ear (the ear trainer was removed in 1.7.0 on purpose), a picture on word cards, the A1 topics the MagyarOK course has and the app lacks (a/az, ikes verbs, megy/jön, -i, -ul/-ül).

## [1.7.1] — 2026-11-19 — «Письмо»: listen to the corrected text

### Added
- The corrected text in «Письмо» can be read aloud, sentence by sentence, with the same Piper voices, voice picker and device-voice fallback as the reader.

## [1.7.0] — 2026-11-19 — «Письмо» (Writing) added, «Слух» (ear trainer) removed

### Added
- **«Письмо» (Writing)** (ADR-085, R24): a «Письмо» screen with pieces of writing with autosave, an authored topic catalogue, a ready prompt for an external chat, a forgiving parser for the pasted answer, and a streamed check by the AI teacher (`/api/writing/*`). Every check is labelled with its model, anchored to the text on the server, and **creates no cards**. Migration `00024_writing.sql`; both tables travel with the profile export/import. The learner can check a piece with the AI teacher (streamed) or copy a ready prompt into an external chat and paste the answer back; errors are shown in red with a hint, the fix, why and the grammar rule.
- `.claude/prompts/correct-writing.md` is now v2 (the line-tagged `TANULOM-CHECK 1` format); the three-stage server reveal and model-written drills of v1 are dropped for writing.

### Removed
- **The ear trainer («Слух», minimal-pair listening) is gone completely** (ADR-084): the screen, its API, Settings card, `hvpt:` config block, the embedded clip archive, `make audio` and the pipeline stage that rendered them. Migration `00023_drop_hvpt.sql` **permanently deletes** the learner's old ear-trainer history (`hvpt_trial`, `hvpt_contrast_state`). Old profile exports that contain those tables still import; an old `config.yaml` with an `hvpt:` block still loads.
- Vowel-length and vowel-quality mistakes in grammar drills are now listed as "no exercise here fixes this" (new key `drill.remedy.perception`) instead of pointing to the trainer.
- The old clips under `<dataDir>/media/hvpt` are no longer used; delete the folder by hand if you want the space back.

## [1.6.2] — 2026-11-19 — Reader: close buttons on translations, the three sentence actions in one row

### Changed
- **Reader word panel:** every translation result (word, machine sentence, AI teacher sentence) has a close button (×).
- The three sentence actions («Перевести предложение», «Перевести ИИ-учителем», «Объяснить слово в предложении») sit in one row with the icon above the label, on the desktop rail and in the phone sheet.

## [1.6.1] — 2026-11-19 — Reader: translate and explain with the AI teacher

### Added
- **Reader: translate a sentence with the AI teacher** (ADR-083) beside the machine translator; each result is labelled with its source and model. If only one of them is available, only that button is shown.
- **Reader: «Объяснить слово в предложении»** asks the AI teacher about the selected word with its sentence, in the word's usual conversation.

## [1.6.0] — 2026-11-19 — Several saved AI tutors, switch with one click

### Added
- **Saved AI tutor profiles** (ADR-082). In Settings → Services, under «ИИ-учитель», an admin can
  save the current tutor (address + model) under a name such as «Домашний ПК» or «Ноутбук» and switch
  between them with one choice; the status line refreshes right away. Profiles can be renamed and
  removed. Up to 8 profiles, names up to 40 characters and unique.
- Admin endpoints `POST /api/admin/llm-profiles`, `PUT`/`DELETE /api/admin/llm-profiles/:id` and
  `POST /api/admin/llm-profiles/:id/activate`; `llmProfiles` and `llmActive` in the settings DTO;
  `llm_profiles` and `llm_active` in `config.yaml`.

### Notes
- `services.llm` stays the single active slot, so nothing that talks to the tutor changed. A hand
  edit of the active tutor shows «Текущий (не сохранён)» and never rewrites a saved profile.
- The access key is still one for all profiles (a per-profile key is a possible later step).
- A duplicate-name error from validation is shown in English in the Russian UI for now.

## [1.5.2] — 2026-11-18 — Fix: flaky tests of the Piper download path broke CI

Tests only; the application behaves exactly as in 1.5.1 (same binary logic, same files, same
manifests, so installs from the `v1.5.2` tag fetch the same pinned bytes).

### Fixed
- **CI failure on `v1.5.1`**: `TestContextCancelAbortsAndLeavesNoPartial` (download cancellation)
  reported "the download never started" after 5 s on a loaded runner. Its "download started"
  signal was a non-blocking send on an unbuffered channel: when the HTTP handler ran before the
  test reached its receive, the signal was dropped for good. The channel is now buffered, the
  wait is 30 s, and if the download ends early the test now reports the error instead of a bare
  timeout. I could not reproduce the failure on a quiet or loaded development machine, so this is
  the most plausible cause, not a proven one; the new diagnostic will name any other cause.
- **Two more timing races found while stress-testing under CPU load** (12 busy loops, `-race`):
  `TestStopDuringTheDownloadCancelsWithoutAnErrorOrPartialFiles` announced a size that differed
  from the pinned size, so the loader sometimes rejected the file as corrupt before the test's
  Stop arrived (it now announces the real size and then stalls); and
  `TestWhileTheVoicesLoadTheCardKeepsShowingTheVoicesStep` checked the child's endpoint the instant
  the start was counted, a moment before it is recorded (it now waits for it).
- After the fixes, 60 stress runs of the Piper packages passed with no failure.

### Known, not changed
- `TestCrashRestartsWithBackoffThenFails` (the translator `mt` supervisor, present since v1.4.0)
  can fail when the machine is heavily overloaded; it did not fail on CI and is out of scope here.

## [1.5.1] — 2026-11-18 — Smaller images: Piper is downloaded once from the project repository

v1.5.0 carried the Piper runtime and the voices inside the app, which made the binary 326 MB and the
Docker image 555 MB. That was too big. They are now fetched once, on demand, from the project's own
repository ([ADR-081](.claude/DECISIONS.md), amends ADR-080). Reading, the voices and the audio bar are unchanged.

### Changed
- **Size:** the binary goes from 326 MB to **46 MB** and the `full` Docker image from 555 MB to **195 MB**;
  no Piper bytes are inside either.
- **Settings → Components → Speech:** «Установить» downloads the runtime and the three voices **once**,
  about **277 MB**, from the project's public repository on GitHub, unpacks them (≈ 430 MB on disk) and
  starts Piper (≈ 70 s end to end in our measurement). Every file is checked against hashes built into the
  app; a file that does not match is refused. Afterwards starting, stopping and booting use no network.
- **Buttons:** «Установить» (first time), «Выключить» / «Включить» (afterwards, offline), «Удалить»
  (removes the runtime, the voices and the download cache). A failed download keeps what it fetched and the
  next press resumes; «Остановить» during the install cancels it.
- **Operators:** new `--tts-base-url` / `TANULOM_TTS_BASE_URL` for a mirror with the same layout (https, or
  http to localhost); `--tts-runtime-dir` and `--voices-dir` now mean "use this local tree, do not download".
  This is the way to install on a machine that cannot reach GitHub.

### Removed
- The embedded runtime and voices: the `ttsbundle` build tag, `make tts-stage`, `TTS_BUNDLE` and
  `scripts/tts_stage.sh`. `make tts-smoke` now tests the real install through a local mirror with the network
  cut, then Enable offline, then Uninstall.

### Requirements and limits
- The first install needs GitHub (`raw.githubusercontent.com`) reachable, or a mirror, or a local tree.
  Speech works offline after that. The files live in the repository (not on PyPI), pinned by hash.
- Supported: macOS 14+ on Apple silicon, Linux amd64 (glibc 2.28+), Linux arm64, in the `full` image. Not
  supported: macOS Intel, Windows, the `slim` image (the browser voice is used). About 300 MB of RAM while on.
- Use an absolute `--data-dir`; a relative one breaks unpacking.
- A tagged release fetches from its own tag. A dev or untagged build fetches from `main` and may report a
  corrupt bundle if `main` has moved on.
- Licences: Piper and espeak-ng are GPL-3.0 and no longer inside the binary or image. The runtime the app
  downloads is the vendored object code in this repository, and the corresponding source stays next to it
  in `services/tts/vendor/source/`; keep it there. Anna and Berta are fine-tuned from `hifi_tts_92`, whose
  licence is still unconfirmed (`langpack/LICENSES.md`).
- **Not verified:** the Linux amd64 bundle was not executed on a real host (arm64 only); the
  sentence-by-sentence playback with real audio was not heard end to end in an automated browser, so
  listen to a text once.

### Upgrade notes
- From 1.5.0: nothing migrates. Open Settings → Components and press «Установить» (a 1.5.0 install had
  nothing to keep). The repository history carries the runtime and voices (≈ 560 MB), so a fresh clone is large.
- Docker: the optional compose `tts` profile now downloads on its first start into its own volume;
  installing from Settings inside the main container does the same and is simpler.

## [1.5.0] — 2026-11-18 — Hungarian voices in the reader, offline

*Superseded by 1.5.1: 1.5.0 shipped the runtime and voices embedded (326 MB binary, 555 MB image); 1.5.1 downloads them once instead, for size.*

The reader can now read any text aloud with natural Hungarian voices that run on your own
computer, and the separate Listen tab is folded into the reader. Piper and the three voices ship
**inside the app**: turning speech on never touches the network, so it keeps working even if the
upstream projects disappear ([ADR-079](.claude/DECISIONS.md), [ADR-080](.claude/DECISIONS.md)).

### Learner-visible
- **Listen to any text.** The reader has an audio bar: play the whole text sentence by sentence
  from the sentence you selected, pause, resume, stop, speed 0.5–1.5×, the current sentence is
  highlighted and scrolled into view. The next sentences are prepared ahead, so there is no gap.
- **Choose who reads to you.** The first time you press play, a dialog offers three voices:
  Anna and Berta (female), Imre (male), each with a sample line. The choice is remembered in the
  browser and can be changed from the audio bar or Settings → Speech.
- **Listening mode inside Reading.** The Listen tab is gone; «Аудирование» is a toggle in the reader
  (`/read/:id?mode=listen`) that keeps everything it had: the three passes (transcript hidden →
  shown → dictation with a diff), repeat/next shadowing by sentence, speed, the coverage warning,
  and recordings with an A/B loop. Uploading your own text with audio moved to the Library
  («Свой текст с аудио»). `/listen` redirects to the Library.
- **Listening hours still count.** All audible playback is reported to the same listening ledger
  that gates the curriculum, and reading time pauses while audio plays, so no second is counted twice.
- **Silent fallback.** If the local voices are off or fail, the reader falls back to your device's
  speech without an error banner. Review cards and practice still use device speech.

### Settings → Components
- **Speech (Piper) is an on/off switch, not an installer.** «Включить» checks the bundled files,
  unpacks them and loads the three voices into memory (about 300 MB while on); «Выключить» frees the
  memory and returns to device speech and survives a restart. «Удалить распакованную среду» frees
  disk space; the engine and voices stay inside the app and are unpacked again on the next «Включить».
- No download, no pip, no model fetch. On a platform without a bundled runtime the card says so
  calmly and the device voice is used.

### Under the hood
- **Vendored, hash-pinned runtime** in `services/tts/vendor/` (371 MB): a standalone Python 3.12 and
  seven wheels (piper-tts 1.8.0, onnxruntime 1.32.0, numpy and four small ones) for macOS arm64,
  Linux amd64 and Linux arm64, every file pinned in `MANIFEST.sha256`/`requirements.lock`.
  `make tts-vendor` is the only target that uses the network (run by a maintainer);
  `make tts-verify` re-hashes everything offline and is part of `make docs-check`.
- **Release builds embed it.** `make build` stages one platform and builds with `-tags ttsbundle`
  (`TTS_BUNDLE=0` opts out): the binary grows to about 326 MB on macOS arm64 and «Включить» works
  with no flags. Dev and test builds stay tag-less. The `full` Docker image does the same
  (about 555 MB, linux/arm64 measured); `slim` has no speech.
- **The three voice models are committed** to the repository (3 × 63 MB, no Git LFS).
- **Server API**: `GET /api/speech/voices`, `POST /api/speech/tts`, `GET /api/speech/audio/:file`
  (auth required; a content-addressed cache under `<data>/cache/tts`, pruned at 512 MiB);
  `ListenProgressRequest.pass` accepts 0 for playback outside listening mode.
- **Offline proof**: `make tts-smoke` synthesises all three voices with outbound network denied
  (macOS `sandbox-exec`, Linux `unshare -rn`); the same was verified with `docker run --network none`.
- Extraction is hardened (tar-slip, symlink and size limits), files are verified while copied and
  unpacked from the verified copy, and the runtime is swapped in atomically.

### Licences and obligations
- Piper and its bundled espeak-ng are **GPL-3.0-or-later**. They run as a separate process and are
  never linked into the Go binary. Their corresponding source (`piper_tts` sdist, `piper1-gpl`
  v1.8.0, espeak-ng at the pinned commit) is committed in `services/tts/vendor/source/` and shipped
  in the `full` image under `/usr/share/doc/tanulom/tts-source/`. If you redistribute a binary or
  image, ship that source with it.
- The voice datasets are CC0. **Anna and Berta are fine-tuned from `hifi_tts_92` (en_US), whose
  licence is not yet confirmed**; this is recorded as open in `langpack/LICENSES.md`.

### Requirements and limits
- Bundled speech runs on macOS 14+ on Apple silicon, Linux amd64 (glibc 2.28+) and Linux arm64.
  Not supported: macOS Intel, Windows, and the `slim` image (the device voice is used there).
- The Linux bundles are verified by hash and by an offline Docker run on arm64; the linux/amd64
  bundle was not executed on a real host. Audio playback was verified through the server, the
  Settings flow and code review; the sentence-by-sentence playback chain with real audio was not
  heard end-to-end in an automated browser (it has no audio clock), so listen to a text once.
- Piper is not shown to be thread-safe, so synthesis is serialised. Pronunciation scoring and
  speech recognition are still not built.

### Upgrade notes
- The repository grows by about 560 MB (371 MB vendored runtime + 190 MB voices); refreshing the
  vendored runtime adds that again, so do it rarely.
- No database migration. Existing listening state and logs are kept as they are.
- The «Слух» (Ear) screen and its minimal-pair training are unchanged; only the Listen tab moved.

## [Unreleased] — polish pass

Answers to the owner's sixteen points: install clarity, mobile, how the app learns, statistics,
the roadmap and a plain list of features. Nothing committed or released.

- **Removed** the optional HuSpaCy context sidecar (`nlp`, ADR-069): no measured benefit, ~2.4 GB RAM. Uncertain words keep the frequency prior and the "uncertain" mark.

### Learner-visible
- **Estimated level and text coverage** (ADR-047): a chip in the top bar («A2.2», «≈71% слов текста»),
  a card on Today, and a section in Progress, always with its method sentence; it can go down.
- **The course grows to three finite tiers** (ADR-057): 24 basic + 20 intermediate + 20 advanced
  core units (about 3 100 words), picked at your own pace; "month N" is gone from the screen. A
  unit now shows how many words you have **learned**, not only how many are in the deck.
- **Today is a roadmap** (ADR-048): level, one next action, today's obligations, words from
  reading, and the course units with checkpoints. The Plan screen is gone; `/plan` redirects.
- **"Next" follows enrolment**: mining a word from a text no longer switches the next unit.
- **Phone layout**: bottom tabs, single-column roadmap, touch-sized review, a row of Hungarian
  letters above the keyboard.
- **«Как это работает»** explains learning steps and that there is no "N correct in a row" rule
  (ADR-051). The scheduler is unchanged.
- **Words shows a stage ladder** (учится, вспоминаем, повторяется, закреплено, знаю) with filters.
- **Grammar** is a path of topics with plain phase names, Lesson | Exercises tabs and the gate
  in numbers (ADR-053).
- **Statistics redesigned**: activity calendar, level and coverage, clearer lemma curve and heatmap.
- **Account menu** holds language, theme, service status and sign-out; the left menu is dynamic.
- **Settings → Components** (ADR-052): what each optional piece is and costs, state and progress.
- **Library reading sets** (ADR-056): 36 ready-made sets of real sentences, imported on a click.

### Content
- **Course**: core units grew to about 1,400 words; 12 optional theme units (ADR-050).
- **Grammar**: five new topics (questions, numerals, pronouns, postpositions, time and date);
  33 topics, 13 with exercises (ADR-055).
- **Starter dictionary** is now 5,725 lemmas, 587,898 forms, 12,858 sentences.

### Install and operations
- **Install the full dictionary from Settings** (ADR-049): checksum-pinned, id-compatibility
  checked, applied on restart. No pack is published yet, so the button says so.
- **In-app Restart** (needs a restart policy; `TANULOM_SUPERVISED`).
- **HuSpaCy sidecar** (`nlp` profile) built, opt-in, selects only among attested readings (ADR-054);
  not run in CI, memory figure is the published one.
- **Docs**: README rewritten around what works today (build from source), docs/FEATURES.md added,
  the 40-minute pack question answered, the pack numbers reconciled.

### Performance
- Locale files load lazily and vendor code is a separate chunk; entry bundle 94 KB to 34 KB.

## [Unreleased] — earlier

The first month of real use, answered. Fourteen reports from the learner using it daily.

### Added
- **Full profile export and import** (ADR-040, superseding ADR-011's "no export" in the shape
  ADR-011 itself called honest). A zip carrying every user-scoped table — both FSRS state
  spaces, the review log, texts and their analyses, glosses, the daily ledger, tutor chats —
  plus your own audio. Columns are *discovered*, so a migration cannot silently drop one; a
  coverage test fails when a new table is neither exported nor excluded with a reason; and the
  import verifies itself by replaying every card's log against the state it arrived with.
  Secrets are left out and both screens say so. Still never an `.apkg`.
- **The card says what «~10 мин» is a step towards** (ADR-039 extended). A four-rung ladder and
  «ещё один верный ответ — и слово уйдёт на дни», from the scheduler's own `RemainingSteps` and
  `PreviewNext` — not a «N correct» threshold, because FSRS has none.
- **An activity chart** (ADR-044): minutes per day split into cards, reading and listening, with
  the daily target as a reference line, a met/unmet status row, a table view and 30/90/365
  ranges. Mounted on Today and on Progress, which previously loaded the rows and discarded them.
- **Reading counts toward the day** (ADR-044). It was the one loop reporting nothing, so an hour
  with a text left the day unmet. Clamped, and counted only while the tab is visible and the
  learner is interacting.
- **The streak explains itself** (ADR-044): the week Mon→Sun, and both halves of today's
  obligation stated separately. No freeze, no repair — those are a point economy.
- **A dictionary entry from the model** for a word the pack lacks (ADR-042), labelled, checked
  word by word against the dictionary, and never material. Plus a chat about one word, one per
  form per day.
- **Tutor chat tabs and bulk delete** (ADR-045): «Чаты» / «Повторение» / «Слова» with counts, and
  a confirmed clear-this-tab. A review chat is one per word per day, so a month of reviewing had
  buried every real conversation.
- **A start screen for the ear trainer**: what it trains, why the voices change, and what it
  cannot promise — before anything plays.

### Changed
- **«В корзину» is now «Знаю»** (ADR-041), and it marks the word known as well as taking it out
  of review. Restore reverts both halves. The machinery is ADR-025's, unchanged.
- **Grammar leads with the exercise on a return visit** (ADR-043). The first visit still opens on
  the lesson — [R4] is not traded away — but a topic with answered drills no longer makes you
  scroll past the whole explanation. «Все темы» became a visible button instead of a ghost one.
- The review start screen's set count is computed over the list the session will actually serve,
  and "new" is split into today's and the backlog. «2 подх. по 30» beside «+119 новых» described
  a session that would not run.
- The plan no longer paints a month as started because the reader happened to add its words: the
  dot follows enrolment, and the row says «из них N уже были в колоде».
- **Asking the AI tutor no longer costs the card anything** (ADR-046, reversing the hint half of
  ADR-034). A question before the answer used to set `usedHint` and cap the grade at Hard, so
  reading an explanation shortened the word's interval. The guardrail that made the cap
  unnecessary was there all along — the model is not given the answer in that phase and the
  answer-naming templates are refused — and the panel now says that instead of stating a price.
  «Подсказка» still caps, because it shows the graded string.

### Fixed
- **A meaning kept from the AI entry vanished on the next click.** The review card's word
  inspector never read `user_gloss`; only the reader's rail did. Both now render it through one
  `SavedGloss` component, with a badge naming whose line it is («ваш словарь» /
  «машинное · <model>»), and the AI entry is not re-offered over a meaning already kept.
- The tutor's context meter no longer freezes. It read the last answer that *had* figures, so one
  answer without usage left it showing the first answer's numbers forever; it now describes the
  answer on screen or says it cannot (ADR-045).
- «Слух» no longer starts playing audio on arrival — and no longer leaves a learner answering a
  2AFC on silence when the browser refuses an un-gestured play.
- `review_log.id` collided on import into a database that already had review logs; rowid aliases
  are now discovered and re-assigned rather than carried.
- The week strip started on Sunday because Vue casts an absent Boolean prop to `false`.
- «Нажмите 🔊» rendered as a blank gap: the app bundles font subsets and loads nothing from the
  network, so emoji have no glyph.
- The model's dictionary entry rendered as raw fenced JSON when the model wrapped its values in
  backticks — ``"lemma": `"feltehetek"``, which no parser takes. The entry is decoded again with
  the ticks removed (they are stripped from every field anyway), the prompt says where they
  belong, and the prose fallback no longer shows the ``` fence.
- The prepared questions in the word panel («Дай ещё три примера…», «Разбери … по частям») did
  nothing when clicked: they are chips without a review card, and the handler returned early on
  exactly that. They are now sent as the questions their labels already are.
- A one-letter word was announced rather than read: the definite article `A` at the head of a
  sentence came out of the voice as «nagy A» — "capital A". One-letter utterances are spoken
  lower-case.

## [1.0.0] — unreleased

The first release: a self-hosted Hungarian trainer that tracks **two memories** — the words a
learner knows and the grammatical features they command — and derives everything else from them.

### Learning core
- FSRS-6 scheduling over two independent state spaces, lemmas and morphological features; one
  answer grades one card and only the features the item required (ADR-003).
- The review queue: due and new counted the way the queue serves them, sets of a per-device
  size, sibling burial across the day, one sentence never twice in a row, a start screen
  where the pile, the set size and the order are chosen (ADR-016, 021, 026, 028).
- A card shows its own memory — retrievability, interval, stability, the tally, what each
  grade would schedule — measured or computed by the library, never a score.
- Undo by delete-and-replay over the review log, bit for bit, fuzz included (ADR-020).
- Free practice that schedules nothing: rounds of a chosen size, an explicit weak-words mode
  (ADR-019, ADR-024). The trash sets a word aside, practised but never scheduled (ADR-025).
- The interleaving gate: blocked practice until rolling accuracy reaches 80 %, then
  interleaved, with hysteresis — and the rule it applied is printed on the screen.

### Material
- A language pack built from Wiktionary, Tatoeba, OpenSubtitles and frequency data, shipped
  inside the binary as a **starter edition** and installed on first boot; the full pack is an
  upgrade you build yourself (ADR-002, ADR-010). Every drill answer is attested in it.
- The reader: paste anything, see two coverage numbers, mine `n+1` words into cards with the
  sentence they came from; per-text review scope (ADR-022).
- A guided 24-unit course that ends and says so, then a catalogue of real Hungarian.
- Twenty-eight grammar topics, each a lesson before a drill; thirteen produce drills, the
  rest say «explained» and mean it.
- The ear trainer: high-variability phonetic training over thirty real-word minimal pairs,
  three CC0 voices, never marked complete (ADR-033).

### The tutor and the translator
- A grammar tutor on a local model: grounded in the pack's lesson, the feature tables, the
  learner's own mastery figures and a CC BY-SA reference corpus; it explains and mints nothing
  (ADR-027, ADR-029). It translates into Hungarian on request, word by word (ADR-030); it has
  a chat's controls — stop, edit-and-resend, a context meter (ADR-031); and it reads the review
  card: prepared questions composed by the server, and a question before the answer counts as
  a hint (ADR-034).
- Sentence translation from a dedicated NLLB model, display-only and always labelled with the
  model that wrote it; a translation in the wrong language says so, and the translator is
  offered wherever the learner's language is missing (ADR-014, 018, 035).

### The app
- One static Go binary with the Vue SPA embedded, one data directory, SQLite, no runtime
  dependencies; optional sidecars for NLP, TTS/ASR, translation and the LLM, and the app is
  fully usable with all of them stopped (ADR-001, ADR-006).
- Speech from the learner's own device by default (ADR-012); accounts with roles; Russian and
  English interfaces, both complete, always (ADR-004).
- Two typefaces — Literata for the material and the headings, Inter for the instrument — and
  five folk-embroidery line drawings on the quiet screens (ADR-036, ADR-037).
- Every failure in one voice, a shell that does not flash, docs that describe what ships, and
  the checks CI runs runnable with `make test` (ADR-038).

### Honest limits, stated in the product
- Per-user FSRS optimisation is absent; the efficiency figure is a simulation.
- Coverage thresholds are English-derived; Hungarian ASR runs at ~11 % WER; three voices only.
- Offline review is planned, not shipped. There is no export: the data directory is yours
  (ADR-011).

[1.0.0]: https://github.com/antlko/learn-hungarian-ai/releases/tag/v1.0.0
