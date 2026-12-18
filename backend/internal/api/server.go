// Package api owns the HTTP server: the Fiber app, middleware, handlers, and the
// copy-on-write path for config changes.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/static"

	"tanulom/internal/components"
	"tanulom/internal/config"
	"tanulom/internal/course"
	"tanulom/internal/curriculum"
	"tanulom/internal/db"
	"tanulom/internal/drill"
	"tanulom/internal/lang"
	"tanulom/internal/morph"
	"tanulom/internal/readsets"
	"tanulom/internal/speech"
	"tanulom/internal/srs"
	"tanulom/internal/tutor"
	"tanulom/internal/web"
)

// Version is the application version, set at build time via -ldflags.
var Version = "dev"

// Server owns the config and database and applies config edits copy-on-write
// under a lock.
type Server struct {
	dataDir string

	mu  sync.RWMutex // guards cfg
	cfg config.Config

	// capCache holds the last service probe. Per server, not per process: two
	// servers (every test builds its own) must not read each other's probes.
	capCache capabilityCache

	// sets is the reading-text catalogue embedded in the binary (ADR-076); never
	// the pack. Immutable after New.
	sets *readsets.Catalog

	db  *db.DB
	app *fiber.App

	// The language pack is installed from the binary on first boot, so it is
	// present in every normal case. It is still nil-able: if the embedded pack
	// cannot be written or opened, the app boots and the features that need it
	// report unavailable, the same way an absent sidecar does — a genuine
	// failure path, not the first-run state. See [ADR-010].
	pack     *lang.Pack
	analyzer *morph.Analyzer
	dag      *curriculum.DAG
	drills   *drill.Generator

	// pending holds drill items that have been served and not yet answered. In
	// memory on purpose — see internal/drill/pending.go.
	pending *drill.Pending

	// cribFlights guards one background translation flight per learner, and bg
	// tracks every detached goroutine so Close can wait for it: a goroutine
	// still writing to s.db after Close fails the race detector.
	//
	// bgCtx is cancelled FIRST, so Close does not sit through a translation
	// that may legitimately take minutes — waiting without cancelling would
	// turn every shutdown into a two-minute hang. See handlers_crib.go.
	cribFlights sync.Map
	warmDrills  bool
	bg          sync.WaitGroup
	bgCtx       context.Context
	// onTutorDelta is a test seam: called after each streamed tutor delta has
	// been taken into the answer. Set before the server serves; nil in production.
	onTutorDelta func()
	bgCancel     context.CancelFunc

	// CEFR band sizes and the frequency total, read once from the read-only
	// pack and cached for the life of the process. handlers_stats_level.go.
	countedMu    sync.Mutex
	countedCache map[int64]countedEntry
	bandsMu      sync.Mutex
	bandsCache   *packBands

	// The guided syllabus: the pack's answer to "what do I do today".
	syllabus *course.Syllabus

	// The grammar tutor's reference corpus, embedded in the binary, and the
	// one-question-in-flight guard per learner. A corpus that fails to load
	// leaves the tutor unavailable with a reason; nothing else is affected.
	// ADR-027.
	tutorKB      *tutor.KB
	tutorFlights sync.Map
	// writingFlights is the one in-flight local writing check per learner (ADR-085).
	writingFlights sync.Map

	// The full language pack's in-app install (ADR-049), and the process
	// signal behind "restart" — a field so a test can observe it instead of
	// ending the test binary.
	packInstaller *lang.Installer
	stopProcess   func()

	// Managed sidecars (ADR-061): children of this process, supervised. Never
	// nil after New; a test may replace it with one built on a fake runner.
	components *components.Manager

	// Piper speech (ADR-079): the on-disk cache and the renderer, and the
	// operator-chosen voices directory (flag/env only, never a route or a config
	// field).
	speech    *speech.Service
	voicesDir string
	// ttsRuntimeDir: the operator's local tts runtime tree (WithTTSRuntimeDir).
	ttsRuntimeDir string
	// ttsBaseURL: the operator's mirror of the repository layout (WithTTSBaseURL).
	ttsBaseURL string
}

// Option adjusts a Server before its components are built. Operator-level
// inputs that must not be reachable from a request or from config.yaml live here.
type Option func(*Server)

// WithDrillWarmup starts a background goroutine after boot that precomputes the
// drill generator's caches, so the first grammar request is not the slow one. It
// never blocks startup, stops with the server, and is off by default so unit
// tests stay deterministic; cmd/tanulom turns it on.
func WithDrillWarmup() Option { return func(s *Server) { s.warmDrills = true } }

// WithVoicesDir points the tts component at the directory holding the Piper
// voice files (--voices-dir / TANULOM_VOICES_DIR). Empty keeps `<data>/voices`.
func WithVoicesDir(dir string) Option { return func(s *Server) { s.voicesDir = dir } }

// WithTTSRuntimeDir points the tts component at a local runtime tree shaped like
// services/tts/vendor (operator flag --tts-runtime-dir; ADR-080): nothing is
// downloaded. Empty means the runtime is fetched at install (ADR-081). Never a
// route or a config field.
func WithTTSRuntimeDir(dir string) Option { return func(s *Server) { s.ttsRuntimeDir = dir } }

// WithTTSBaseURL points the tts download at an operator's mirror of the
// repository layout (--tts-base-url / TANULOM_TTS_BASE_URL; https, or http on
// loopback; validated by the caller). Empty means raw.githubusercontent.com.
func WithTTSBaseURL(u string) Option { return func(s *Server) { s.ttsBaseURL = u } }

// New wires a server against a data directory, creating it if needed.
func New(dataDir string, opts ...Option) (*Server, error) {
	return NewWithCatalog(dataDir, nil, opts...)
}

// NewWithCatalog is New with an explicit reading-text catalogue (tests); nil
// means the one embedded in the binary. A malformed embedded catalogue is a
// build defect, so boot fails rather than run with an empty library.
func NewWithCatalog(dataDir string, cat *readsets.Catalog, opts ...Option) (*Server, error) {
	if cat == nil {
		var err error
		if cat, err = readsets.Default(); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	// media only. `backups/` used to be created here for the staged restore that
	// went with internal/export ([ADR-011]); nothing has written to it since, and
	// an empty directory named `backups` in the learner's data dir is a promise
	// the app does not keep. A backup is a tar of this whole directory.
	if err := os.MkdirAll(filepath.Join(dataDir, "media"), 0o755); err != nil {
		return nil, fmt.Errorf("create media dir: %w", err)
	}

	cfg, err := config.Load(dataDir)
	if err != nil {
		return nil, err
	}
	database, err := db.Open(db.Path(dataDir))
	if err != nil {
		return nil, err
	}
	if n, err := database.PurgeExpiredSessions(); err == nil && n > 0 {
		slog.Info("purged expired sessions", "count", n)
	}

	s := &Server{dataDir: dataDir, cfg: cfg, db: database, sets: cat,
		pending:       drill.NewPending(),
		packInstaller: lang.NewInstaller(dataDir), stopProcess: signalSelfTerm}
	s.bgCtx, s.bgCancel = context.WithCancel(context.Background())
	for _, o := range opts {
		o(s)
	}
	s.speech = speech.New(filepath.Join(dataDir, "cache", "tts"))
	s.components = s.newComponents()
	s.reconcileStepsOnce()
	s.backfillNoteOriginsOnce()
	s.loadPack()
	s.syncSetTextsOnce()
	if kb, err := tutor.LoadKB(); err != nil {
		slog.Error("tutor corpus unavailable", "error", err)
	} else {
		s.tutorKB = kb
	}
	s.app = s.buildApp()
	// Last, and off the boot path: with every component absent (the default,
	// and the whole of the distroless image) this does nothing at all.
	s.autoStartComponents()
	return s, nil
}

// reconcileStepsOnce runs the one-time replay repair behind migration 00011.
//
// It lives here and not in the migration because replay needs the configured
// desiredRetention and gate window, and migrations run inside db.Open before
// any config has been read. Marker-gated in app_meta; on failure the marker is
// NOT set, the server boots anyway (stored state is stale but self-consistent),
// and the next start retries. Replay is deterministic, so a re-run after a
// half-recorded success changes nothing. See ADR-020.
func (s *Server) reconcileStepsOnce() {
	cfg := s.Config()
	sched := srs.NewScheduler(cfg.Review.DesiredRetention)

	if _, done, err := s.db.Meta("steps_reconciled"); err == nil && !done {
		cards, features, err := srs.ReconcileSteps(s.db.DB, sched, cfg.Drill.GateWindow)
		if err != nil {
			slog.Error("FSRS steps reconciliation failed; will retry next start", "error", err)
		} else {
			slog.Info("FSRS steps reconciled", "cards_changed", cards, "features_changed", features)
			if err := s.db.SetMeta("steps_reconciled", "v1"); err != nil {
				slog.Error("could not record steps reconciliation", "error", err)
			}
		}
	}

}

// loadPack installs the embedded starter pack if the data directory has no
// usable one, then opens it. A pack that cannot be installed or opened is
// logged and the server starts anyway: there is nowhere better to report it
// than a running UI, and refusing to boot would take the report down with it.
func (s *Server) loadPack() {
	// The binary carries a starter pack, so "no language pack" is a state the
	// learner should never reach: on a fresh data directory — or one holding a
	// truncated download — we install the embedded pack and carry on. Failing
	// that, the app still boots and every language feature reports unavailable,
	// the same way an absent sidecar does.
	s.applyPendingPack()
	version, installed, err := lang.EnsurePack(s.dataDir)
	if err != nil {
		slog.Error("no usable language pack and the starter could not be installed",
			"data_dir", s.dataDir, "error", err)
		return
	}
	if installed {
		slog.Info("starter language pack installed", "version", version)
	}
	p, err := lang.Open(lang.Path(s.dataDir, version))
	if err != nil {
		slog.Error("language pack could not be opened", "version", version, "error", err)
		return
	}
	s.pack = p
	s.analyzer = morph.NewAnalyzer(p)

	// A pack whose curriculum DAG is broken still serves reading and review;
	// only the grammar screen goes unavailable, and it says why. Refusing to
	// boot over it would take out four working loops to protect one.
	dag, err := curriculum.Load(p)
	if err != nil {
		slog.Error("curriculum unavailable", "error", err)
		return
	}
	s.dag = dag
	s.drills = drill.NewGenerator(p, s.analyzer, dag)
	if s.warmDrills {
		gen, ctx := s.drills, s.bgCtx
		s.bg.Add(1)
		go func() {
			defer s.bg.Done()
			gen.Warm(ctx)
		}()
	}

	// A pack without a course still serves everything else; the plan screen
	// says the pack carries no syllabus rather than the app refusing to boot.
	syl, err := course.Load(p)
	if err != nil {
		slog.Error("course unavailable", "error", err)
	} else {
		s.syllabus = syl
	}
}

// applyPendingPack swaps in a pack an admin installed from Settings (ADR-049).
// It must run before anything opens the pack: the install only parks the
// verified file, and replacing the live one inside a running process would
// change what already-pooled connections read.
func (s *Server) applyPendingPack() {
	res := lang.ApplyPending(s.bgCtx, s.dataDir, s.db.DB)
	s.packInstaller.SetBootResult(res)
}

// Pack returns the loaded language pack, or nil.
func (s *Server) Pack() *lang.Pack { return s.pack }

// App exposes the Fiber app for listening and for tests.
func (s *Server) App() *fiber.App { return s.app }

// Close releases resources.
func (s *Server) Close() error {
	// Cancel first, then wait: detached work writes to s.db, so closing under
	// it is a race — but waiting on an uncancelled network call is a hang.
	if s.bgCancel != nil {
		s.bgCancel()
	}
	s.bg.Wait()
	// Children go before the database: they are independent processes, but
	// nothing may outlive the server that supervises them.
	s.shutdownComponents()
	if s.packInstaller != nil {
		s.packInstaller.Wait() // it shares bgCtx, so this returns promptly
	}
	if s.pack != nil {
		_ = s.pack.Close()
	}
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// Config returns a snapshot of the running config. The returned value is a deep
// copy, so callers cannot mutate the live one by accident.
func (s *Server) Config() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Clone()
}

// updateConfig is the ONLY sanctioned way to change config.yaml:
// clone -> mutate -> validate -> atomic save -> swap, all under the write lock.
// Never assign to s.cfg anywhere else.
func (s *Server) updateConfig(mutate func(*config.Config)) ([]config.ErrClamped, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.cfg.Clone()
	mutate(&next)

	clamped, err := next.Validate()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if err := config.Save(s.dataDir, next); err != nil {
		return nil, err
	}
	s.cfg = next
	return clamped, nil
}

func (s *Server) buildApp() *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:      "tanulom",
		ErrorHandler: errorHandler,
		BodyLimit:    64 * 1024 * 1024, // EPUB uploads and audio recordings
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
	})

	app.Use(recover.New())
	app.Use(requestLogger)

	api := app.Group("/api")

	// Unauthenticated.
	api.Get("/bootstrap", s.handleBootstrap)

	// Auth routes are rate-limited per IP: they are the only endpoints where
	// guessing is useful to an attacker.
	authLimiter := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(c fiber.Ctx) error {
			return fiber.NewError(fiber.StatusTooManyRequests, "too many attempts, try again shortly")
		},
	})
	api.Post("/setup", authLimiter, s.handleSetup)
	api.Post("/login", authLimiter, s.handleLogin)
	api.Post("/logout", s.handleLogout)

	// Authenticated. Middleware is attached per route rather than to the /api
	// group: a group-level Use would match every path under /api, so a typo'd
	// endpoint would answer 401 instead of 404 and the API 404 below would be
	// unreachable.
	//
	// Fiber v3 runs route handlers in argument order, so middleware goes FIRST.
	// Putting it last silently makes it run after the handler — which for a rate
	// limiter means no limiting at all.
	api.Get("/me", s.requireAuth, s.handleMe)
	api.Post("/me/password", s.requireAuth, s.handleChangeOwnPassword)
	api.Get("/settings", s.requireAuth, s.handleGetSettings)
	api.Get("/capabilities", s.requireAuth, s.handleCapabilities)

	// Language and morphology.
	api.Post("/analyze", s.requireAuth, s.handleAnalyze)
	// The learner's own dictionary, for the words the pack does not carry.
	// A dictionary entry from the language model, for a word the pack does
	// not have. Displayed and labelled; it reaches a gloss only on an explicit
	// save and a card only after «Принять как своё». NOT a tutor route — the
	// tutor mints nothing and that separation is enforced by a test.
	// ADR-042, .claude/prompts/word-entry.md
	api.Get("/words/ai-entry/status", s.requireAuth, s.handleAIEntryStatus)
	api.Post("/words/:form/entry", s.requireAuth, s.handleAIEntry)
	api.Get("/glosses/:form", s.requireAuth, s.handleGetGloss)
	api.Put("/glosses/:form", s.requireAuth, s.handlePutGloss)
	api.Delete("/glosses/:form", s.requireAuth, s.handleDeleteGloss)
	api.Get("/lemma/:id", s.requireAuth, s.handleLemma)
	api.Get("/lemma/:id/examples", s.requireAuth, s.handleLemmaExamples)
	api.Get("/features", s.requireAuth, s.handleFeatures)
	api.Get("/pictures/:file", s.requireAuth, s.handlePicture)
	api.Get("/breakdown", s.requireAuth, s.handleBreakdown)
	api.Post("/morph/correction", s.requireAuth, s.handleCreateCorrection)
	api.Delete("/morph/correction", s.requireAuth, s.handleDeleteCorrection)
	api.Get("/morph/corrections", s.requireAuth, s.handleListCorrections)

	// Review.
	api.Get("/review/queue", s.requireAuth, s.handleQueue)
	api.Post("/review/answer", s.requireAuth, s.handleAnswer)
	api.Post("/review/undo", s.requireAuth, s.handleUndo)
	api.Get("/review/words", s.requireAuth, s.handleVocabStatus)
	api.Post("/review/words", s.requireAuth, s.handleAddVocab)
	// Free practice is a separate mode, not a second queue: it schedules
	// nothing. Its own routes so that can never be confused. See ADR-019.
	api.Get("/practice/queue", s.requireAuth, s.handlePracticeQueue)
	api.Post("/practice/answer", s.requireAuth, s.handlePracticeAnswer)
	api.Get("/review/forecast", s.requireAuth, s.handleForecast)
	api.Post("/notes", s.requireAuth, s.handleCreateNote)
	// «Знаю»: a word the learner has taken out of the queue because they
	// already know it. Not a delete — the note, its cards, their FSRS state
	// and every review_log row survive, which is what makes restore return the
	// card overdue and keeps undo working across it. See handlers_trash.go,
	// ADR-025 and ADR-041.
	//
	// `/know` is the name the client uses; `/trash` is the same handler under
	// the name it shipped with, kept so an older tab and the stored tests do
	// not break on a rename.
	api.Get("/trash", s.requireAuth, s.handleTrashList)
	api.Post("/notes/:id/know", s.requireAuth, s.handleTrashNote)
	api.Post("/notes/:id/trash", s.requireAuth, s.handleTrashNote)
	api.Post("/notes/:id/restore", s.requireAuth, s.handleRestoreNote)
	api.Get("/stats/mastery", s.requireAuth, s.handleMastery)
	// The words browser: «что выучилось» as a readable, searchable list.
	api.Get("/words", s.requireAuth, s.handleWords)

	// The learner's own data, whole: export it, or replace this profile with
	// one exported elsewhere. ADR-040 — and see internal/profile for why the
	// shape is a full dump rather than the `.apkg` ADR-011 removed. Both act
	// on the ACTING user; there is no route that reads another account.
	api.Get("/profile/export", s.requireAuth, s.handleProfileExport)
	api.Get("/profile/size", s.requireAuth, s.handleProfileSize)
	api.Post("/profile/import", s.requireAuth, s.handleProfileImport)

	// Reading time in the daily ledger. The reader was the one loop that
	// reported nothing, so an hour with a text left «21 / 90 мин» unmoved and
	// the day unmet. ADR-044, handlers_reading.go.
	api.Post("/reading/progress", s.requireAuth, s.handleReadingProgress)

	// Progress.
	api.Get("/stats/overview", s.requireAuth, s.handleOverview)
	api.Get("/stats/level", s.requireAuth, s.handleStatsLevel)
	api.Get("/stats/deck", s.requireAuth, s.handleStatsDeck)
	api.Get("/stats/spelling", s.requireAuth, s.handleStatsSpelling)
	api.Get("/stats/level/band/:band", s.requireAuth, s.handleStatsLevelBand)
	api.Post("/checkpoints", s.requireAuth, s.handleCheckpoint)
	api.Post("/today/human", s.requireAuth, s.handleAttestHuman)

	// Grammar and curriculum.
	api.Get("/curriculum", s.requireAuth, s.handleCurriculum)
	api.Get("/curriculum/:code", s.requireAuth, s.handleTopic)
	api.Get("/grammar/topics/:code/examples", s.requireAuth, s.handleTopicExamples)
	api.Get("/drill/next", s.requireAuth, s.handleDrillNext)
	api.Post("/drill/answer", s.requireAuth, s.handleDrillAnswer)
	api.Get("/placement", s.requireAuth, s.handlePlacement)
	api.Post("/placement", s.requireAuth, s.handlePlacementAction)
	// The grammar tutor: threads are conversations with an optional pinned
	// topic, the lesson is found per question, answers stream as server-sent
	// events, and nothing it says becomes a card. ADR-027, ADR-029.
	api.Get("/tutor", s.requireAuth, s.handleTutorList)
	// Clear a whole tab. A review thread is one per word per day, so a month
	// of reviewing leaves hundreds and one-at-a-time was the only way out.
	api.Delete("/tutor", s.requireAuth, s.handleTutorDeleteAll)
	api.Post("/tutor", s.requireAuth, s.handleTutorCreate)
	// The lesson panel's route is registered before the id route: Fiber
	// matches in order, and "topic" is not a thread id.
	api.Get("/tutor/new", s.requireAuth, s.handleTutorNew)
	api.Get("/tutor/review", s.requireAuth, s.handleTutorReviewToday)
	// Today's chat about one WORD, from the inspector. Keyed on the form
	// rather than a note, because the words worth asking about are often the
	// ones the pack cannot resolve. ADR-042.
	api.Get("/tutor/word/:form", s.requireAuth, s.handleTutorWordToday)
	api.Get("/tutor/topic/:code", s.requireAuth, s.handleTutorForTopic)
	api.Get("/tutor/:id", s.requireAuth, s.handleTutorThread)
	api.Post("/tutor/:id", s.requireAuth, s.handleTutorAsk)
	api.Post("/tutor/:id/stop", s.requireAuth, s.handleTutorStop)
	api.Delete("/tutor/:id", s.requireAuth, s.handleTutorDelete)

	// «Письмо» (ADR-085): pieces of writing and the checks on them. Per-user,
	// any signed-in learner; nothing here creates a card (a test counts).
	api.Get("/writing/topics", s.requireAuth, s.handleWritingTopics)
	api.Post("/writing/time", s.requireAuth, s.handleScreenTime)
	api.Post("/grammar/time", s.requireAuth, s.handleScreenTime)
	api.Post("/writing/checks/stop", s.requireAuth, s.handleWritingCheckStop)
	api.Get("/writing", s.requireAuth, s.handleWritingList)
	api.Post("/writing", s.requireAuth, s.handleWritingCreate)
	api.Get("/writing/:id", s.requireAuth, s.handleWritingGet)
	api.Put("/writing/:id", s.requireAuth, s.handleWritingUpdate)
	api.Delete("/writing/:id", s.requireAuth, s.handleWritingDelete)
	api.Post("/writing/:id/prompt", s.requireAuth, s.handleWritingPrompt)
	api.Post("/writing/:id/checks/external", s.requireAuth, s.handleWritingExternal)
	api.Post("/writing/:id/checks/local", s.requireAuth, s.handleWritingCheckLocal)
	api.Get("/writing/:id/checks/:checkId", s.requireAuth, s.handleWritingCheckGet)
	api.Delete("/writing/:id/checks/:checkId", s.requireAuth, s.handleWritingCheckDelete)
	// «Занятия» (ADR-104): live classes with a teacher. Per-user; mints nothing.
	api.Get("/classes", s.requireAuth, s.handleClassList)
	api.Post("/classes", s.requireAuth, s.handleClassCreate)
	api.Get("/classes/:id", s.requireAuth, s.handleClassGet)
	api.Patch("/classes/:id", s.requireAuth, s.handleClassPatch)
	api.Delete("/classes/:id", s.requireAuth, s.handleClassDelete)
	api.Post("/classes/:id/suggest", s.requireAuth, s.handleClassSuggest)

	// «Подготовка к экзамену» (ADR-096): an embedded catalogue plus the
	// learner's own marks. The culture mock route precedes the :code route.
	api.Get("/exam", s.requireAuth, s.handleExam)
	api.Get("/exam/culture/mock", s.requireAuth, s.handleExamCultureMock)
	api.Get("/exam/:track/:code", s.requireAuth, s.handleExamTopic)
	api.Put("/exam/:track/:code/progress", s.requireAuth, s.handleExamProgress)

	// Listening.
	api.Post("/listen/material", s.requireAuth, s.handleListenUpload)
	api.Get("/listen/:id/state", s.requireAuth, s.handleListenState)
	api.Post("/listen/:id/progress", s.requireAuth, s.handleListenProgress)

	// Piper speech (ADR-079). Cached WAVs live outside /media on purpose: they
	// are a cache, served only through the auth-checked route below.
	api.Get("/speech/voices", s.requireAuth, s.handleSpeechVoices)
	api.Post("/speech/tts", s.requireAuth, limitBody(speechBodyLimit), s.handleSpeechTTS)
	api.Get("/speech/audio/:file", s.requireAuth, s.handleSpeechAudio)

	// The guided course and the hand-off catalogue.
	api.Get("/course", s.requireAuth, s.handleCourse)
	api.Post("/course/:code/enrol", s.requireAuth, s.handleEnrolUnit)
	api.Get("/course/units/:code/phrases", s.requireAuth, s.handleUnitPhrases)
	// AI-written sentences for words the pack cannot illustrate (ADR-073).
	api.Post("/course/units/:code/words/:lemma/propose", s.requireAuth, s.handleCourseWordPropose)
	api.Post("/course/units/:code/words/:lemma/accept", s.requireAuth, s.handleCourseWordAccept)
	api.Get("/resources", s.requireAuth, s.handleResources)

	// Reading library.
	api.Get("/texts", s.requireAuth, s.handleListTexts)
	api.Post("/texts", s.requireAuth, s.handleCreateText)
	api.Get("/texts/:id", s.requireAuth, s.handleGetText)
	api.Delete("/texts/:id", s.requireAuth, s.handleDeleteText)
	api.Get("/texts/:id/next", s.requireAuth, s.handleNextSentences)
	// Ready-made sets (pack sentences, or a labelled written dialogue), imported as
	// ordinary texts; the preview shows one before it is added. ADR-056, ADR-066.
	api.Get("/library/sets", s.requireAuth, s.handleLibrarySets)
	api.Get("/library/sets/:code", s.requireAuth, s.handleLibrarySet)
	api.Post("/library/sets/:code/import", s.requireAuth, s.handleImportLibrarySet)
	// A text's estimated level: the learner's own verdict, or a labelled second
	// opinion from the configured model. ADR-023.
	api.Put("/texts/:id/level", s.requireAuth, s.handleSetLevel)
	api.Post("/texts/:id/level", s.requireAuth, s.handleLLMLevel)
	api.Post("/knowledge/lemma", s.requireAuth, s.handleSetKnown)
	api.Post("/translate", s.requireAuth, s.handleTranslate)
	// The AI Teacher's translation of a sentence (saves nothing) and the
	// learner's explicit keep / reset of it. ADR-078.
	api.Post("/sentence-translation/teacher", s.requireAuth, s.handleTeacherTranslate)
	api.Put("/sentence-translation", s.requireAuth, s.handleSaveSentenceTranslation)
	api.Delete("/sentence-translation", s.requireAuth, s.handleDeleteSentenceTranslation)
	// The translation sidecar's own state, which the capability probe cannot
	// carry: it flattens the 503 a downloading model returns into "unreachable".
	api.Get("/mt/status", s.requireAuth, s.handleMTStatus)
	api.Post("/mt/warmup", s.requireAuth, s.requireAdmin, s.handleMTWarmup)

	// Admin-only: settings are global (config.yaml), so a learner must not edit them.
	api.Put("/settings", s.requireAuth, s.requireAdmin, s.handleUpdateSettings)

	// Admin-only: the optional full language pack, the restart that loads it,
	// and the components overview. The pack's URL and checksum come from
	// config.yaml, never from these requests. ADR-049.
	api.Post("/admin/services/:name/paused", s.requireAuth, s.requireAdmin, s.handleServicePaused)
	api.Post("/admin/llm-profiles", s.requireAuth, s.requireAdmin, s.handleLLMProfileCreate)
	api.Put("/admin/llm-profiles/:id", s.requireAuth, s.requireAdmin, s.handleLLMProfileUpdate)
	api.Delete("/admin/llm-profiles/:id", s.requireAuth, s.requireAdmin, s.handleLLMProfileDelete)
	api.Post("/admin/llm-profiles/:id/activate", s.requireAuth, s.requireAdmin, s.handleLLMProfileActivate)
	api.Post("/admin/pack/install", s.requireAuth, s.requireAdmin, s.handlePackInstallStart)
	api.Get("/admin/pack/install", s.requireAuth, s.requireAdmin, s.handlePackInstallStatus)
	api.Post("/admin/components/:id/install", s.requireAuth, s.requireAdmin, s.handleComponentInstall)
	api.Post("/admin/components/:id/start", s.requireAuth, s.requireAdmin, s.handleComponentStart)
	api.Post("/admin/components/:id/stop", s.requireAuth, s.requireAdmin, s.handleComponentStop)
	api.Post("/admin/components/:id/uninstall", s.requireAuth, s.requireAdmin, s.handleComponentUninstall)
	api.Post("/admin/restart", s.requireAuth, s.requireAdmin, s.handleAdminRestart)
	api.Get("/admin/components", s.requireAuth, s.requireAdmin, s.handleAdminComponents)

	// Admin-only: account management. Changing your own password is above, on
	// /me/password, because it is the one thing here every learner may do.
	api.Get("/users", s.requireAuth, s.requireAdmin, s.handleListUsers)
	api.Post("/users", s.requireAuth, s.requireAdmin, s.handleCreateUser)
	api.Patch("/users/:id", s.requireAuth, s.requireAdmin, s.handleUpdateUser)
	api.Delete("/users/:id", s.requireAuth, s.requireAdmin, s.handleDeleteUser)

	// Anything else under /api is a 404 in the API's own error shape. Registered
	// last so real routes win, and before the SPA so an unknown endpoint never
	// returns index.html to a fetch() that expected JSON.
	api.Use(func(c fiber.Ctx) error {
		return fiber.NewError(fiber.StatusNotFound, "no such endpoint")
	})

	// Learner-uploaded and generated media.
	app.Use("/media", static.New(filepath.Join(s.dataDir, "media")))

	// Cache policy for the SPA.
	//
	// Vite fingerprints every asset, so `/assets/*` is immutable and can be
	// cached for a year. `index.html` is NOT fingerprinted — it is the file that
	// names the current asset hashes — so it must never be cached. Getting this
	// wrong means a user who has visited before keeps loading an old index.html
	// after an update, and therefore keeps running the previous build while the
	// server happily serves the new assets nobody asks for.
	app.Use("/", func(c fiber.Ctx) error {
		path := c.Path()
		switch {
		case strings.HasPrefix(path, "/assets/"):
			c.Set("Cache-Control", "public, max-age=31536000, immutable")
		case strings.HasPrefix(path, "/api/"), strings.HasPrefix(path, "/media/"):
			// handled elsewhere
		default:
			c.Set("Cache-Control", "no-cache, must-revalidate")
		}
		err := c.Next()
		// The static middleware types by extension and does not know .webmanifest
		// (it answered text/plain); installability checks want the real type.
		if strings.HasSuffix(path, ".webmanifest") && c.Response().StatusCode() == fiber.StatusOK {
			c.Set("Content-Type", "application/manifest+json")
		}
		return err
	})

	// SPA: serve the embedded build, falling back to index.html so client-side
	// routes deep-link correctly. Registered last so /api always wins.
	spa := web.FS()
	serveIndex := indexHandler(spa)

	// `/` and `/index.html` are served by hand rather than by the static
	// middleware — see indexHandler for why the middleware cannot do it. Both
	// registered BEFORE the catch-all so they win on exact match.
	// HEAD as well as GET: `app.Get` does not imply HEAD, and without this the
	// two methods take different code paths — HEAD would fall through to the
	// static middleware and answer with the modtime semantics this handler
	// exists to avoid. Browsers navigate with GET, but proxies and health
	// checks probe with HEAD, and a divergence here is a bug waiting for one
	// of them.
	for _, path := range []string{"/", "/index.html"} {
		app.Get(path, serveIndex)
		app.Head(path, serveIndex)
	}

	app.Use("/", static.New("", static.Config{
		FS:         spa,
		IndexNames: []string{"index.html"},
		NotFoundHandler: func(c fiber.Ctx) error {
			// A missing fingerprinted asset is a 404, not the shell. Handing
			// back index.html with a 200 for a `.js` request makes the browser
			// parse HTML as JavaScript: it dies on `<`, and the symptom is a
			// blank page rather than the missing file it actually is.
			if strings.HasPrefix(c.Path(), "/assets/") {
				return fiber.NewError(fiber.StatusNotFound, "no such asset")
			}
			return serveIndex(c)
		},
	}))

	return app
}

// indexHandler serves index.html with CONTENT-based revalidation.
//
// The embedded filesystem has no modification times: every file reports the
// zero instant. Fiber's static middleware does its 304 by comparing that
// against `If-Modified-Since`, so index.html answered "not modified" to every
// conditional request any browser ever made — including requests carrying a
// date decades in the future.
//
// The consequence was a black screen after an update. `index.html` is the one
// file that is NOT fingerprinted; it is the file that names the current asset
// hashes. A browser that had opened the app once kept its first copy forever,
// that copy pointed at asset filenames the new build no longer contains, and
// the app booted into nothing until a hard reload. The `no-cache` header above
// was correct and did not help: no-cache means "revalidate", and revalidation
// was the broken part.
//
// An ETag over the bytes fixes it because the bytes are what actually change.
// The file is read once at startup — it is embedded, it cannot change under a
// running process, and re-reading it per request would buy nothing.
func indexHandler(spa fs.FS) fiber.Handler {
	body, err := fs.ReadFile(spa, "index.html")
	if err != nil {
		// A build without an index is a broken build, and every route below
		// depends on it. Serving a clear error beats serving a blank page.
		slog.Error("embedded SPA has no index.html", "error", err)
		return func(c fiber.Ctx) error {
			return fiber.NewError(fiber.StatusInternalServerError, "the UI build is missing")
		}
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`

	return func(c fiber.Ctx) error {
		c.Set("Cache-Control", "no-cache, must-revalidate")
		c.Set("ETag", etag)
		if c.Get("If-None-Match") == etag {
			return c.SendStatus(fiber.StatusNotModified)
		}
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.Status(fiber.StatusOK).Send(body)
	}
}

// requestLogger emits one structured line per request.
func requestLogger(c fiber.Ctx) error {
	start := time.Now()
	err := c.Next()
	slog.DebugContext(c.Context(), "request",
		"method", c.Method(),
		"path", c.Path(),
		"status", c.Response().StatusCode(),
		"duration_ms", time.Since(start).Milliseconds(),
	)
	return err
}
