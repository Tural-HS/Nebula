# Nebula

Self-hosted work management platform (projects, HR, sales, finance registers). Live at nebula.fintez.az (single VPS, Docker Compose, ADR-0015/0018). Repo: github.com/Tural-HS/Nebula.

## Stack
- Backend: Go 1.27 (`cmd/nebula`, `internal/*`), Postgres 19, Keycloak (OIDC), Mailpit in dev, goose migrations embedded from `migrations/`.
- Web: `web/` React 19 + Vite 8 + TypeScript 6 + Tailwind 4 + TanStack Query/Virtual. Node 26 via fnm (`web/.nvmrc`).
- UI languages: az, en, tr, ru (ADR-0025). Azerbaijani is the primary language.

## Commands
- `make up` / `make down`: full stack in Docker. `make run`: API via `go run` with deps in Docker.
- `make test` (unit, race), `make test-integration` (each test gets its own temp Postgres DB), `make lint`, `make vuln`.
- `make web-check`: npm audit, eslint (`--max-warnings 0`), `tsc -b --noEmit`, vitest, build.
- `make check`: everything CI runs. Run it before saying a change is done.
- E2E: `cd web && npx playwright test <spec>`; needs the stack up. Always scope to the relevant spec(s); the full suite (~120 specs) is slow.
- Dev users: alice / bob (`make -s token USER=alice`). Preview: `.claude/launch.json` → `nebula-web` on :5173.

## Rules
- **Migrations**: next number = highest in `migrations/` on `origin/main` + 1. Check again right before merging; parallel branches have collided before (kc-provision used 00039/00040, later taken on main). Each file: header comment (purpose, ADR, locking note), `-- +goose Up` / `-- +goose Down`, `SET LOCAL lock_timeout = '5s';`. Prefer metadata-only changes; explain any lock taken.
- **ADRs**: every behavioural or architectural decision gets `docs/adr/NNNN-kebab-title.md` (next number), written in **Azerbaijani**, format: Status / Tarix / Əsas, then Kontekst, Qərarlar table (Qərar | Səbəb | Alternativ və niyə yox), Nəticələr. Link new ADRs from README.
- **Language**: README, ADR, ROADMAP, runbooks, release notes in Azerbaijani. Code, identifiers, comments, commit messages, commands in English.
- **i18n**: every user-visible string goes through i18n and must be added to all four locales (`web/src/locales/{az,en,tr,ru}` and the matching `web/src/i18n-*.ts`). No hardcoded UI text.
- **Security first**: authz check on every endpoint (workspace membership + role), version checks for concurrent edits, SSRF-safe outbound HTTP via `internal/safehttp`, secrets encrypted via `internal/secretbox`, never log tokens or secrets. Pin dependency versions; CI pins tools (e.g. govulncheck@vX.Y.Z), never `@latest`.
- **Tests**: new Go logic gets unit tests; DB behaviour gets integration tests (`internal/testdb`); user flows get a Playwright spec in `web/e2e/`.
- **Commits**: conventional prefix (`feat:`, `fix:`, …), imperative, English. Release = `v*` tag → `release.yml` publishes images; release notes go to `docs/releases/vX.Y.Z.md` with the published image digests.
- **Worktrees**: feature work happens in `.claude/worktrees/<name>`; the main checkout may hold someone else's uncommitted work: never reset, stash or overwrite it.

## Map
- `internal/server`: HTTP handlers. `internal/store`: SQL. `internal/engine`: background job handlers (event fan-out, automation, notifications). `internal/worker`: DB-backed job queue runner. `internal/formula`: formula fields. `internal/mail`, `mailroute`: email. `internal/evidence`: signed audit export.
- `docs/adr` (decisions), `docs/runbooks`, `docs/ROADMAP.md`, `docs/design` (design rounds/screenshots), `deploy/production` (prod runbook).
