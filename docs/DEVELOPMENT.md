# Development

A Go backend (`backend/`) serving a Vue 3 SPA (`web-ui/`). In production the built SPA is
embedded into the binary; in development the two run side by side with Vite proxying to Go.

## Prerequisites

- **Go** 1.26+
- **Node** 22+ (24 recommended — see `web-ui/package.json` `engines`)
- **Python** 3.11+ *only if* you rebuild the language pack
- **Docker** for image builds

## Two toolchains, two directories

Run `npm` from `web-ui/`. Run `go` from `backend/`. They are separate projects that ship as one
binary.

## Running locally without Docker

The `Makefile` at the repo root drives both toolchains together. **Docker is not needed for any
of it** — only for building the published image. `make` on its own prints every target:

```bash
git clone https://github.com/antlko/learn-hungarian-ai.git
cd tanulom
make deps    # go mod download + npm ci + the pipeline's requirements into langpack/.venv
make dev     # backend and Vite together, in the foreground
```

**After every `git pull`, `make build`** (or `make run`). The binary you are running embeds the
SPA it was built with: a fix that is in the tree and not in `bin/tanulom` is invisible, and
reads as "the button is still not there".

| Target | What it does |
|---|---|
| `make dev` | Runs the Go API **and** the Vite dev server in one terminal. Ctrl-C stops both. |
| `make backend` / `make frontend` | Either half alone, when you want two terminals. |
| `make spa` | Builds the SPA and embeds it into `backend/internal/web/dist`. |
| `make build` | `spa`, then the static `CGO_ENABLED=0` binary into `bin/tanulom` (≈ 46 MB; no Piper bytes, [ADR-081](../.claude/DECISIONS.md#adr-081)). `GOOS=linux GOARCH=arm64 make build` cross-builds. |
| `make run` | `build`, then serves UI + API from that one binary against `./data`. |
| `make test` | Everything CI gates on: Go vet/build/test with `-race`, then type-check, lint (locale parity included), SPA build, then `docs-check`. |
| `make docs-check` | Research citations resolve, every note states its code impact, both locales carry the same keys. `scripts/docs-check.sh`. |
| `make test-backend` / `make test-frontend` | Either half. |
| `make lint` / `make fmt` | gofmt + `go vet` + oxlint/eslint; or rewrite in place. |
| `make langpack` | Rebuilds `data/langpack-hu-v1.sqlite` (see the caveats below). |
| `make refresh-curriculum` (alias `make refresh`) | Rewrites features, course and topic structure in an existing pack (lesson prose is overlaid from `lessons.json`, see `make lessons`). Seconds, no downloads. Stop the server first. |
| `make lessons` / `make lessons-check` | `lessons`: exports `pipeline/lessons.py` to the committed `backend/internal/curriculum/lessons.json`, which the binary overlays on the pack's lesson text ([ADR-103](../.claude/DECISIONS.md#adr-103)); `lessons-check`: fails when it is stale. Editing a lesson needs no `make refresh`/`make starter`. |
| `make texts` / `make texts-check` | `texts`: validates `langpack/texts/*.json` against `$(PACK)` (read-only) and rewrites the committed `backend/internal/readsets/catalog.json` the binary embeds ([ADR-076](../.claude/DECISIONS.md#adr-076)); `texts-check`: fails when that file is stale (no pack needed). Edit texts, `make texts`, commit, deploy: no `make refresh`. |
| `make voices` | Fetches the three CC0 Piper voice models (the same files are committed in `langpack/voices` by the owner). |
| `make tts` | Runs the Piper speech component on `http://localhost:5000` from the **local vendored tree** (no download): `go run ./cmd/tanulom component run tts --host 127.0.0.1 --port 5000 --data-dir .tts-data --voices-dir langpack/voices --tts-runtime-dir services/tts/vendor`. The first start unpacks ≈ 430 MB into the gitignored `.tts-data/` (`TTS_SCRATCH=` to move it); Ctrl-C stops it. |
| `make tts-vendor` | Maintainer only, **the one target that uses the network**: refreshes `services/tts/vendor/` (python-build-standalone tarballs, hash-pinned wheels, GPL source, `MANIFEST.sha256`, `requirements.lock`) and rewrites the voices manifest. Roughly 0.5 GB of repository history per refresh. Then run `make sync-components`. |
| `make tts-verify` | Re-hashes `services/tts/vendor/` and `langpack/voices/` against their manifests and `requirements.lock`, offline; part of `make docs-check`. |
| `make tts-smoke` | End-to-end proof ([ADR-081](../.claude/DECISIONS.md#adr-081)), `scripts/tts_smoke.sh`: serves this checkout through a local http mirror (`--tts-base-url`), cuts the network except loopback (macOS `sandbox-exec`, Linux `unshare -rn`), runs Install, checks the three voices synthesise, Disable, Enable offline, then Uninstall. No external service. Note: under `sandbox-exec` whole-body file serving truncates (a sandbox artefact). |
| `make subtitles` / `make verbs` | Add the recurrence-filtered OpenSubtitles sentences / the generated indicative verb cells to an existing pack. |
| `make tutor-kb` | Regenerates the tutor's reference corpus (`backend/internal/tutor/kb/src-*.md`). |
| `make sync-components` | Copies the `services/mt` and `services/tts` sources into `backend/internal/components/src/` ([ADR-061](../.claude/DECISIONS.md#adr-061)) **and** the hash manifests (`services/tts/vendor/MANIFEST.sha256`, `requirements.lock`, `langpack/voices/MANIFEST.sha256`) into `backend/internal/components/ttsfetch/data/` (what the binary verifies downloads against, [ADR-081](../.claude/DECISIONS.md#adr-081)); run it after editing a service or re-vendoring, the drift tests fail otherwise. `python3 scripts/tts_vendor.py voices` (offline) rewrites only the voices manifest after a voice file changes. |
| `make mt` | Runs the translation sidecar locally; weights under `MT_MODEL_DIR` (default `~/.cache/tanulom-mt`). |
| `make venv` | Creates `langpack/.venv` and installs `langpack/requirements.txt`; `make deps` runs it. |
| `make starter` | Re-embeds the starter pack into the Go tree. **Commit the result.** |
| `make clean` | Removes build output. **Never touches `./data`.** |

Overridable: `DATA_DIR`, `PACK`, `PYTHON`, `VERSION`, `DEV_ADDR`, `GO_TEST_FLAGS`, `MT_MODEL_DIR`.
`GO_TEST_FLAGS` defaults to `-race -count=1`, what CI runs; the race detector needs a C toolchain
(macOS: `xcode-select --install`), so on a machine without one use
`make test GO_TEST_FLAGS=-count=1`. `PYTHON` finds `langpack/.venv` on its own once `make deps`
has created it; nothing installs into the system interpreter.

Open **http://localhost:5173** for `make dev`. Vite proxies `/api` and `/media` to the backend
(see `web-ui/vite.config.ts`), so cookies and requests work end to end. Both sides hot-reload.

Two things the Makefile knows that are easy to get wrong by hand:

- **`make dev` pins the backend to `:8012`** (`DEV_ADDR`), because the Vite proxy target is
  written literally in `vite.config.ts` and the two have to agree. It happens to equal
  `config.DefaultAddr` today, but it is not read from it — change one and you must change the
  other, or every `/api` call from the dev SPA 502s with no clue why. `make run` passes no
  `--addr` at all, so the single binary uses the configured default.
- **`//go:embed all:dist` does not compile when `backend/internal/web/dist` is absent**, which is
  every fresh clone. Any Go target writes a placeholder there first, for the same reason
  `ci.yml` has a "Stub embedded SPA" step. It never overwrites a real `make spa` build.

## Doing it by hand

The Makefile is a convenience, not a dependency. The underlying commands:

```bash
# Two dev servers, two terminals
cd backend  && go run ./cmd/tanulom --data-dir ../data --addr :8012
cd web-ui   && npm install && npm run dev

# The single binary
cd web-ui && npm ci && npm run build && cd ..
rm -rf backend/internal/web/dist && cp -r web-ui/dist backend/internal/web/dist
cd backend && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/tanulom ./cmd/tanulom
cd .. && ./bin/tanulom --data-dir ./data
```

The `Dockerfile` automates exactly these steps across build stages.

## Quality gates

**Frontend** (from `web-ui/`):

```bash
npm run type-check   # vue-tsc, no emit
npm run lint         # oxlint → eslint, both --fix
npm run build        # type-check + production build
```

**Backend** (from `backend/`):

```bash
go vet ./...
go test ./...
go build ./...
```

Both run in `.github/workflows/ci.yml` on every PR, and `make test` runs the same set locally.

## Language pack

You do **not** need to build the pack to develop, and there is nothing to fetch: the binary
installs its embedded starter pack into the data directory on first boot. It is a real pack —
5,725 lemmas, the whole 24-unit course, so every screen works against it. To rebuild — see [`LANGPACK.md`](LANGPACK.md) — expect hours and tens
of GB of scratch space; it is built on a workstation — CI does not build packs, it tests
against the embedded starter.

**Editing content does not cost a rebuild.** Lesson prose (`pipeline/lessons.py`) reaches every
install through an embedded catalogue (ADR-103): edit it, run `make lessons`, commit
`backend/internal/curriculum/lessons.json` — no pack rewrite, no `make starter`. The feature
inventory, the course and the topic structure are pure Python literals too:
`make refresh-curriculum` rewrites those tables in an existing pack in seconds. Stop the server
first — the app treats a pack as read-only and this is a build step writing to one — and then
run `make starter` and commit, or the binary goes on shipping the old text.

### Upgrading your own pack

A pack you built earlier keeps its old lessons until you refresh it. With the **server stopped**:

```bash
cp data/langpack-hu-v1.sqlite data/langpack-hu-v1.sqlite.bak-$(date +%Y%m%d)
make refresh          # lessons, features, course — seconds
```

An older pack may still carry the removed ear trainer's `minimal_pair` / `pair_audio` tables; they are
unused and harmless, and `<data>/media/hvpt` can be deleted by hand (ADR-084).

## The embedded SPA has no modification times

`//go:embed` reports the zero instant as every file's mtime, so any 304 based on
`If-Modified-Since` answers "not modified" to every conditional request ever made. That is
harmless for `/assets/*` — Vite fingerprints them, so a given name's bytes never change — and it
was a real bug for `index.html`, the one file that is NOT fingerprinted and the file that names
the current asset hashes.

The symptom was a blank page after `make run`: a browser that had opened the app once kept its
first `index.html` forever, that copy pointed at asset filenames the new build no longer
contained, and nothing rendered until a hard reload. `Cache-Control: no-cache` was already set
and did not help — no-cache means "revalidate", and revalidation was the broken half.

`api.indexHandler` therefore serves `index.html` itself, with an **ETag over the bytes**, for
both GET and HEAD. A missing `/assets/*` file is a 404 rather than the SPA shell, because HTML
returned for a `.js` request dies in the parser and produces the same blank page for a different
reason. Pinned by `spa_cache_test.go`.

## Optional sidecars

```bash
docker compose --profile mt --profile speech up -d
```

The app probes them at startup and via `GET /api/capabilities`. **Develop with them stopped at
least some of the time** — the invariant that the core works alone is easy to break by accident
and hard to notice.

Speech is not one of them. `tts` defaults to the `device` provider — the browser's own Web
Speech API — so the 🔊 controls, the `listen`/`spell` review directions and the listening
screen's read-aloud all work with nothing running
([ADR-012](../.claude/DECISIONS.md#adr-012)). A TTS sidecar is still supported and still
better: `make tts` runs the Piper component natively on `:5000` from the local vendored tree, and `make dev`/`make backend` pass
`--voices-dir ../langpack/voices` and `--tts-runtime-dir ../services/tts/vendor` (absolute) so the managed `tts` component uses
the checkout and does not download (`TANULOM_VOICES_DIR` / `TANULOM_TTS_RUNTIME_DIR` are the env equivalents). A tag-less
`make build` binary run **without** those flags downloads from ref `main` and reports `componentBundleCorrupt` if `main`'s files differ
from the manifests it embeds. To try the real download path use `make tts-smoke` or `--tts-base-url http://127.0.0.1:PORT`.

**Re-vendoring and publishing.** The installed app fetches from the repository, so the files must be on the ref
**before** anything can install from it: `make tts-vendor`, `make sync-components`, `make tts-verify`, commit and
**push the files to `main`**, and only then tag (`vX.Y.Z`; a tag's build fetches from its own tag, so a tag whose
commit lacks the files cannot install). Before cutting a tag, `langpack/voices/MANIFEST.sha256`, `backend/internal/components/ttsfetch/data/*` and the vendor files must already be committed and pushed to the tag's commit: a fresh clone has to compile (`go:embed` of `ttsfetch/data`) and the tag's build fetches those files from the tag. Do this rarely: each refresh adds ≈ 0.5 GB to the history.
To develop the no-voice path, disable Hungarian voices in the OS or switch the toggle
off in **Settings → Speech**: the UI must show the reason, never a silent dead button.

## The tutor's reference corpus

`backend/internal/tutor/kb/` is embedded into the binary. The `src-*.md` files are generated —
`make tutor-kb` fetches Wikipedia, Wiktionary and the public-domain FSI course into
`langpack/cache/tutor/` and converts them; pass `PACK=` to point the diacritic restoration at a
different pack. The `ref-*.md` files are written by hand. Commit the outputs: `//go:embed` on a
missing file is a compile error. To try the tutor without a model, any OpenAI-compatible
endpoint that streams `data:` events will do; `handlers_tutor_test.go` shows the minimum.

## Testing conventions

- Backend uses stdlib `testing`: table-driven, `httptest` for handlers, a temp-file SQLite per
  test. Add tests beside the package.
- **Golden tests** for morphology live in `internal/morph/testdata/` against a held-out UD
  Hungarian sample. These are the product's quality floor — if they regress, `n+1` and the
  heatmap are wrong.
- **Real-pack tests** (`*_realpack_test.go` in `internal/drill` and `internal/morph`) run the
  generators and the segmenter against the actual `data/langpack-hu-v1.sqlite` when present and
  skip cleanly in CI. Point them elsewhere with `TANULOM_TEST_PACK=/path/to/pack.sqlite`.
- **Pipeline tests** are plain functions under `langpack/tests/`; run them with `pytest` if you
  have it, or import-and-call (the repo's Python needs no extra deps for these).
- **Property test:** replaying a `review_log` through FSRS must reproduce stored card state
  exactly. If this fails, review history is not trustworthy.
- **CI is amd64; your laptop is probably arm64, and FSRS does not agree across the two.** Go
  fuses multiply-adds on arm64 only, so go-fsrs's interval fuzz draws a different number from
  the same seed on each, and stability and difficulty differ in their last bit
  (ARCHITECTURE.md §5.7). A test that passes here and fails in CI on a due date or a
  scheduled-days count is pinning a fuzzed day; assert something structural instead. Reproduce
  the CI result on an Apple Silicon Mac with Rosetta installed:

  ```bash
  cd backend && GOARCH=amd64 go test ./internal/srs/ -run TestReconcileRepairsLossyHistory -count=1
  ```
- **No frontend test framework is wired.** Verify UI changes by running the dev servers. Do not
  invent an `npm test` command.

## Known noise

A traceback mentioning `json_extensions` and a `.pth` file at every Python start is a broken
namespace-package hook in the **system** Python 3.11, not in the project: the venv does not
load it, and it is harmless. `pip uninstall json-extensions` in that interpreter, or deleting
the `.pth`, silences it.

## Conventions that bite

- **Icons: `@lucide/vue`**, not `lucide-vue-next` (deprecated). Some names changed in v1
  (`Home`→`House`); verify with `type-check`.
- **Tailwind v4 resets buttons to `cursor: default`.** Reuse `buttonVariants`, `TabsTrigger`,
  `SelectTrigger`, `DropdownMenuItem` rather than hand-rolling a bare `<button>`.
- **shadcn-vue primitives in `src/components/ui` are single-word by design** — `eslint.config.ts`
  disables `vue/multi-word-component-names` for that directory only.
- **Migrations:** add `internal/db/migrations/NNNNN_name.sql` with `-- +goose Up` / `-- +goose
  Down`, dialect `sqlite3`. **Never edit an applied migration.** They are embedded and run inside
  `db.Open`; there is no migrate step.
- **`config.yaml` is mutated only through `Server.updateConfig`.** New `Config` fields must also
  be added to `config/clone.go`.
- **Frontend types mirror `dto.go`** (camelCase). Change both together.
- **Fiber handlers** return `fiber.NewError(code, msg)`; the central `errorHandler` renders
  `{"error": msg}` — the shape the frontend expects. Success via `c.JSON`.
- **Both locales, always.** A PR adding an `en` key without `ru` fails review.
- **Pedagogical code cites its note:**
  `// [R5] blocked-first ... see .claude/research/05-interleaving.md`
- **Behaviour change → doc change in the same commit.** `docs/` is the contract.

## Third-party assets

Bundled third-party material (the Noto Emoji SVGs in `backend/internal/pictures/svg/`, Apache-2.0) is
credited in `NOTICE`, with its licence text in `THIRD_PARTY_LICENSES/`. Add an asset only together with its
licence file and a `NOTICE` entry (state any modification); keep the picture set under 1.5 MB embedded
([ADR-089](../.claude/DECISIONS.md#adr-089)).

## Performance budget

Measure with `cd web-ui && npm run build` (vite prints raw and gzip size per chunk) and the total
with `find dist -name '*.js' | xargs cat | wc -c`.

- **Locales load on demand.** `src/i18n.ts` starts with no messages; `main.ts` awaits
  `setLocale(<active>)` before mounting, so only the learner's language (ru ~33 kB gzip, en ~26 kB)
  is downloaded. Switching language fetches the other one first, then flips. The runtime
  `fallbackLocale` therefore only works in dev; key parity is guaranteed by `npm run lint:locales`.
- **`vendor` chunk** (vue, vue-router, pinia, vue-i18n) is split in `vite.config.ts` so an app
  release does not invalidate the framework in the browser cache.
- Numbers after B11: entry `index` ~34 kB raw / ~11 kB gzip, `vendor` ~197 kB raw / ~72 kB gzip,
  total JS ~848 kB raw across both locales (a session loads only one).
- **Rule: no new heavy dependency without measuring** the before/after of the entry chunk and
  total bytes. Route views stay lazy; do not statically import a view or `reka-ui` (unused).
