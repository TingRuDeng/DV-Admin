# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

**语言约定：所有回复一律使用中文。**

`AGENTS.md` is the repository's single authoritative rules entry (branching, quality gates, doc sync) and is enforced by `scripts/validate_docs.py`. Read it before any change; this file summarizes it and adds cross-cutting facts that take several files to discover. Project docs are in Chinese; `docs/README.md` is the navigation entry and `docs/AI_CONTEXT.md` is the short task-routing map.

## Repository shape

DV-Admin is an RBAC admin platform: one Vue 3 frontend plus **two alternative backend implementations** of the same API.

- `frontend/`: Vue 3 + TypeScript + Element Plus + Vite 8 + Pinia + Vue Router 5 (dev server on port 9527, proxies `/dev-api` to `127.0.0.1:8769`).
- `backend/`: Django 5.2 + DRF + simplejwt + Channels (Python ≥3.11, package `drf_admin`), default development database SQLite and production PostgreSQL 16.
- `go-backend/`: Go 1.24 + `chi` + `pgx/v5` + `sqlc` + `goose` + `go-redis/v9` + `go-jose/v4`, PostgreSQL 16 only.

Django and Go are **not** upstream/downstream services. Both default to port 8769 in local development, and you run only one at a time. Any change to a shared API contract (path, method, params, response fields, pagination, error codes) must be made in **both** backends and checked against the callers in `frontend/src/api/` and `go-backend/openapi.yaml`.

Never commit directly on `master`/`main`; work on a branch or worktree. Commits follow Conventional Commits (`frontend/commitlint.config.cjs`).

## Commands

### Frontend (`cd frontend`; Node ≥24, pnpm pinned via `packageManager`)

```bash
pnpm install --frozen-lockfile
pnpm run dev                     # or ./dev.sh start
pnpm run quality                 # lint:check + vue-tsc type-check + vitest (read-only)
pnpm run lint                    # auto-fix eslint + prettier + stylelint
pnpm run build                   # type-check + vite build
pnpm run audit:prod              # prod dependency audit (high/critical + expiring exemptions)
pnpm exec vitest run src/utils/__tests__/route-meta.test.ts     # single unit test file
pnpm run test:e2e:smoke          # Playwright smoke; starts its own Vite, API mocked via page.route
pnpm exec playwright test e2e/shell-layout.spec.ts --workers=1  # single E2E spec
VITE_APP_PORT=19527 pnpm run test:e2e:smoke                     # if 9527 is occupied
```

Playwright takes its port from `frontend/.env.development`; don't hardcode ports.

### Django (`cd backend`)

```bash
uv sync --group dev
cp .env.example .env.dev
uv run python manage.py migrate --env dev
uv run python manage.py loaddata init_data.json --env dev    # seed: admin/123456, visitor/123456
./dev.sh start                   # runserver 0.0.0.0:8769 in background; logs in logs/dev/dev.log
uv run ruff check .
uv run pytest                                                   # all tests
uv run pytest drf_admin/apps/system/test_roles.py::RolesListTestCase::test_get_roles_list   # single test
uv run python manage.py makemigrations --env dev
```

`manage.py` consumes `--env <name>` and loads `backend/.env.<name>` (default `dev`). pytest uses `drf_admin.settings_test` (in-memory SQLite, MD5 hasher, `DEFAULT_PERMISSION_CLASSES = AllowAny`) together with the tracked `backend/.env.test`.

### Go (`cd go-backend`)

```bash
go mod download
go run ./cmd/server migrate      # requires DATABASE_URL pointing to PostgreSQL 16
go run ./cmd/server seed         # only APP_ENV=development or test
go run ./cmd/server serve        # default 0.0.0.0:8769, production image uses PORT=8000
go run ./cmd/server healthcheck  # GET /health/ready on 127.0.0.1:$PORT
go run ./cmd/server import-django --src <bundle_dir> [--dry-run]
go vet ./...
go test -race -count=1 ./...
go test -race -count=1 ./internal/modules/system   # single package
golangci-lint run
go test -tags=integration -race -count=1 ./internal/integration/...   # needs PostgreSQL 16 + REDIS_URL
make sqlc                        # regenerate internal/db/sqlcgen from internal/db/queries
```

`go-backend/openapi.yaml` is the authoritative OpenAPI 3.0.3 contract. Non-production may serve docs UI separately, but production does not expose it. `cmd/server` is the single assembly entry: `serve`, `migrate`, `seed`, `healthcheck`, and `import-django`; `migrate` only needs `DATABASE_URL` and runs once in a dedicated service/job.

### Repo-root validators (the "Validate docs" CI step; run from the repo root)

```bash
python3 scripts/validate_docs.py . --profile generic
python3 scripts/validate_api_contracts.py .
python3 scripts/validate_model_contracts.py .
python3 scripts/validate_route_components.py .
python3 scripts/validate_django_migrations.py .
python3 scripts/validate_dependency_audit.py
python3 -m unittest discover -s tests -v
```

### Heavy gates (CI; need extra infrastructure)

- Real-backend browser smoke with no API mocks, one run per backend. Run them sequentially, because both write to the same report dirs:
  - `(cd backend && RUN_REAL_BACKEND_PLAYWRIGHT=1 .venv/bin/pytest drf_admin/utils/runtime_api_contracts/test_live_http_contract.py::DjangoLiveHttpContractTestCase::test_shared_frontend_flow_over_real_django_http)`
  - `(cd go-backend && RUN_REAL_BACKEND_PLAYWRIGHT=1 go test -tags=integration -count=1 -v ./internal/integration -run TestLiveHTTP)` (needs PostgreSQL 16 and Redis plus `DATABASE_URL`, `REDIS_URL`; CI sets `NO_PROXY=localhost,127.0.0.1,::1`).
- `python3 scripts/verify_production_images.py --backend backend|go|all` needs Docker; `all` verifies both images and both compose overlays.
- `scripts/verify_mysql_grants.py --backend django` needs a MySQL 8 instance; only the Django grant-concurrency gate is maintained.

## Redis is required, including for tests

Login throttling needs Redis in **every** environment for both backends. There is no in-memory fallback; without Redis, login returns HTTP 503, so start Redis before local dev login. Django `pytest` starts its own throwaway Redis through `scripts/redis_test_server.py`, so the `redis-server` binary must be on `PATH` for `pytest` to run at all. Go unit tests do not require Redis; Go integration tests require a real `REDIS_URL` and PostgreSQL `DATABASE_URL` (CI provides both as services). Non-security caches may fall back to memory in Django. Go production token revocation and login throttling fail closed and may not silently degrade.

## Cross-backend architecture

**Response envelopes.** Django returns `{code, msg, errors, data}`; Go returns `{code, message, data}`. Success is `code == 20000`, and `40001` means the access token is invalid, which triggers one refresh and one retry in the frontend (`frontend/src/enums/api/code-enum.ts`, `frontend/src/utils/request.ts`). The frontend boundary reads `errors`, `msg`, and `message` in order. Pagination is `list/total` in responses and `pageNum/pageSize` in requests on both backends.

**Naming and JSON.** Database columns are snake_case and the frontend uses camelCase. Django converts automatically via `CamelCaseMiddleWare` plus camel-case parsers and renderers, so never convert by hand; Django middleware order matters (CORS → RequestId → IP blacklist → OperationLog → Response → CamelCase), and `X-Request-ID` ties responses to `OperationLog.request_id`. Go maps snake_case database columns to camelCase JSON at serialization boundaries with struct tags and does not manually rewrite business-layer data.

**Executable contract catalog in `scripts/` and `tests/`.** It is checked statically from the root and at runtime in each backend:
- `api_contracts.py` holds envelope and pagination assertions. `api_endpoint_contracts.py` plus per-domain `api_endpoint_*_contracts.py` lock method, path, permission and key fields of critical endpoints. `api_field_contracts.py` / `api_frontend_field_contracts.py` lock response field sets on backend and frontend sides.
- `api_runtime_route_contracts.py` registers **every** business route. `backend/drf_admin/utils/test_runtime_route_inventory.py` enumerates real Django routers; `go-backend/cmd/server/openapi_routes_test.go` walks real `chi` routes and cross-checks `httpapi.RouteRegistry`, `go-backend/openapi.yaml`, critical endpoints and the registry. When you add, remove or change a route, register it through `httpapi.RouteRegistry`, update `openapi.yaml`, and update this registry.
- `api_route_coverage_validation.py` statically checks Django URLConf coverage and Go `openapi.yaml` method/path/permission/security/contract-key coverage, including bidirectional OpenAPI checks.
- `field_permission_contracts.py` and `field_permission_contract_validation.py` keep field-level permission codes consistent across Django runtime code, the Django seed tree (`backend/init_data.json`) and Go runtime code.
- OIDC policy is locked by `tests/fixtures/oidc_policy_golden.json` (130 vectors, public JWKs and pre-signed JWTs only) through `scripts/oidc_policy_golden.py`: Django runs it from `backend/drf_admin/apps/oauth/test_oidc_policy_golden.py`, Go runs the same vectors in `go-backend/internal/modules/oauth/oidc_policy_golden_test.go`, and `tests/test_oidc_policy_contract.py` guards both entrypoints. Root contract tests also cover grant policy, import lookup, pinyin and route sharing (`tests/test_*_contract.py`).
- If you change a contract, also update tests on all three sides (Django, Go, frontend), `docs/API_ENDPOINTS.md`, and `go-backend/openapi.yaml` as applicable.

**Layering.**
- Django: `drf_admin/apps/{oauth,system,information,files}/`, each with `views/`, `serializers/`, `services/`, `filters/` and `urls.py`, mounted under `api/v1/` in `drf_admin/urls.py`. Tests sit next to the code as `test_*.py`.
- Go: `cmd/server/` assembles modules and platform dependencies explicitly; `internal/modules/{oauth,system,information,files}/` contain domain route metadata, handlers, services and query helpers; `internal/platform/{http,auth,audit,media}/` holds cross-cutting envelope, host/CORS, JWT/Redis revocation, login throttle, audit masking, access cache and media/avatar budgets; `internal/db/{migrations,sqlcgen,queries}/` holds goose SQL, sqlc output and static queries; `internal/importdjango/` validates and imports Django NDJSON bundles. Business modules do not depend on concrete transport UI concerns, and platform packages do not import business modules.

**RBAC and security boundaries.** These are enforced server-side in both backends; see the permissions section of `docs/ARCHITECTURE.md` before changing them.
- Model: users → roles → permissions (all N:M). Permission types are `CATALOG`, `MENU`, `BUTTON` and `EXTLINK`, with codes like `system:users:add`.
- Role `dataScope` (data scope) filters queries with five levels: all, self, department, department and children, custom departments. Go generates parameterized predicates in `internal/modules/system/data_scope.go`; Django uses ORM expressions.
- Field-level read masking and write rejection are controlled by codes like `system:users:field:plain` / `system:users:field:write`.
- Delegated admins may only grant subsets of their own permissions; writes lock the operator first, then the targets (`GrantBoundary` in both backends).
- After role, permission or menu changes, the permission cache must be invalidated. Django does this with signals registered in `SystemConfig.ready()`. Go bumps per-user and global access-cache versions through the helpers in `internal/modules/system/service.go`.
- OIDC uses authorization code + PKCE (S256), JWKS/state/nonce/issuer/audience/algorithm checks and a shared 130-vector Golden JSON. Go implements provider HTTP calls with standard library `net/http` and JOSE verification with `go-jose/v4`; Django uses `requests` and its byte-compatible `oidc_policy.py` semantics.
- Passwords use 15–128 character policy plus common-password rejection; `pbkdf2_sha256` 600,000 rounds is written and `bcrypt` plus `"!"` disabled prefixes are verified. Production config fails closed on weak secrets, placeholder passwords, non-PostgreSQL URLs, missing Redis/allowed hosts, wildcard hosts/CORS and invalid OIDC URLs.

**Migrations.**
- Django model changes need a complete migration chain; `validate_django_migrations.py` checks that it is tracked.
- Go model changes need goose migrations under `go-backend/internal/db/migrations/` and updated `go-backend/internal/db/sqlcgen/models.go` (or `make sqlc`); update `go-backend/internal/importdjango/` constraints and run `python3 scripts/validate_model_contracts.py .` plus `go test ./...`. Production runs `/app/server migrate` once in a dedicated service/job before `/app/server serve`, never concurrently inside app workers. First-time takeover of an existing Go database requires a backup and schema check before explicit migration.

## Frontend architecture

- Menus and routes come from the backend (dynamic routing). Backend `meta` is normalized into `RouteMeta` in `src/utils/route-meta.ts`. KeepAlive keys come from `meta.cacheKey`, then the route name, and fall back to `fullPath` only for dynamic routes (`src/utils/view-cache.ts`, `store/modules/tags-view-store.ts`).
- State lives in `store/modules/user-store.ts` (auth) and `permission-store.ts` (routes). All HTTP goes through the shared request instance in `src/utils/request.ts`, called from `src/api/`.
- Pages in `src/views` use `ProSearch` / `ProTable(request)` / `ProFormDrawer` and wire paging through `src/utils/pro-table-request.ts` (`createPageRequest` / `createListRequest`).
- Styles are layered `tokens → theme → foundation → skins → pages`. Pages compose `PageShell`, `FilterPanel` and `DataPanel`, and icons go through `components/AppIcon`.
- ADR-0001 (`docs/ADR-0001-FRONTEND-MODERNIZATION.md`) is complete. Bulk page migration is stopped, and shell or visual work must not change backend menu fields, component paths, shared APIs, or the store and Pro-component protocols. Historical stage evidence is archived at [FRONTEND_OPTIMIZATION_BACKLOG.md](docs/archive/FRONTEND_OPTIMIZATION_BACKLOG.md).

## Documentation rules (CI-enforced)

- `AGENTS.md` and every `docs/*.md` (except `docs/archive/` and `docs/AGENT_STARTER_PROMPT.md`) must keep the `ai_summary` frontmatter (`purpose`, `read_when`, `source_of_truth`, `verify_with`, `stale_when`) and the headings `## Purpose`, `## Source of truth`, `## Key facts`, `## How to verify` and `## Stale when`.
- Every `source_of_truth` path must exist, and `verify_with` entries must be concrete commands.
- No placeholder words (`TODO`, `TBD`, `待补充`, …) and no absolute machine paths (`/Users/…`).
- `AGENTS.md` may be at most 350 lines and `docs/AI_CONTEXT.md` at most 120.
- Every relative markdown link anywhere in the repo must resolve.
- When code changes, sync the matching docs:

  | Change | Doc |
  |---|---|
  | API | `docs/API_ENDPOINTS.md` |
  | Models | `docs/DATABASE_SCHEMA.md` |
  | Architecture or flow | `docs/ARCHITECTURE.md` |
  | New pitfall | `docs/KNOWN_PITFALLS.md` |
  | Tech debt | `docs/TECH_DEBT.md` |

  The checklist is `docs/DOC_SYNC_CHECKLIST.md`. Check `docs/KNOWN_PITFALLS.md` before debugging.
- For non-trivial changes (architecture, shared backend/frontend contracts, behavior, tooling, tests, on-disk/config formats), write or update a note under `.agents/notes/` per the `write-notes-like-deepseek` skill, and commit it with the code.
- Scope, `.trellis/` division of labor and the Node 24 verification commands are defined in `AGENTS.md` → `## 架构决策笔记（write-notes-like-deepseek）`.
