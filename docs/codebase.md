# Codebase map

Where things are and which conventions to follow, so a change does not start with exploring.
`AGENTS.md` has the layout and the checklist; this page has what you only learn by reading the
code. Keep it to pointers: the code is the detail.

## Domain services

- Every service is `Service{q sqlc.Querier; tx db.TxRunner}` with `NewService(q, tx)`
  (`internal/asset/service.go`). The caller comes from `access.From(ctx)`.
- A write over several statements runs in `s.tx.InTx(ctx, func(q sqlc.Querier) error {...})`.
- **Several services in one transaction:** inside `InTx`, build them over `db.SameTx(q)`.
  `internal/vidispineimport/service.go` (`Import`) and `internal/devdata/scenarios.go` (`newServices`) do
  this. Services built with `db.PoolTx` open their own transaction per call.
- Never call another system inside a transaction: read first, then open it
  (`vidispineimport.Service.Import`).
- Database errors go through `domain.FromPG` (`FromPGDelete` for deletes). An unknown foreign key
  or an enum value the database rejects becomes `INVALID_INPUT` there; services do not check
  those in Go first.
- Permission checks: `access.RequireAdmin(ctx)`, `access.RequireAsset(ctx, q, id, level)`,
  `access.RequireProject(...)`. `access.System()` is the administrator principal of the CLI and
  dev data; it has no user id, so `created_by` is NULL.
- **Audit:** every write method returns through `access.Audited(ctx, err, "object.verb", id,
  attrs...)`, which logs `audit: change` when `err` is nil and returns `err`. Code that runs
  several services in one transaction wraps them in `access.HoldAudit` and releases on commit
  (`vidispineimport.Service.Import`); dev-data scenarios run under `access.WithoutAudit`.
  `TestAuditLog` and `TestAuditLogOfAnImport` (`e2e/graph_test.go`) show the expected records.
- Administrator-only today: programs (create/delete), storage locations, all file writes, users
  and groups, Vidispine import and refresh.
- `access.RequirePersonAdmin(ctx)` is `RequireAdmin` minus machine clients. Use it for anything
  that creates service accounts or administrators (`internal/access/serviceaccount.go`).
- A caller can be a service account (`Principal.Service`). It is an `app_user` row, so nothing
  else in a service has to know.
- Sign-in is `access.Service.SignIn`: `person` creates or updates the row, `serviceAccountOf`
  only finds one. Which of the two a token gets is decided before that, from its groups, in
  `auth.JWKSVerifier.Verify` (`Identity.Service`).

## Services are constructed in three places

A new service, or a new dependency of one, must be added to all of them:

1. `internal/app/app.go` (`New`): production wiring, and the `graph.Resolver` fields.
   `media.Service` is wired here only: it serves `/media/` (`HandlerOptions.Media`), not GraphQL.
2. `e2e/graph_test.go` (`probedServices`): the same over a fault-injecting database.
3. `internal/devdata/scenarios.go` (`services`, `newServices`): for scenarios.

`graph.Resolver` (`internal/graph/resolver.go`) holds concrete `*Service` pointers.

## Data model facts that are easy to miss

- Ids are `XX-<ULID>` and checked by the database, so an external id can never be a primary key.
  External ids go in `asset.legacy_ids` (text array, GIN index, `AssetFilter.legacyId`,
  `GetAssetByLegacyID`). It has no unique constraint; see `LockLegacyID`.
- Free-form JSON: `asset.metadata`, `rendition.metadata`, `rendition.overrides`, `file.probe`.
  All must be JSON objects (`domain.JSONObject`). `SetAssetMetadataKey` replaces one key.
- A file is identified by its hashes; `file.Register` is an idempotent upsert by hash and adds
  copies. A hash is required. Copy paths are relative, without `..`.
- `updateAsset` and the other `update…` operations replace every editable field. Their UPDATE
  statement takes `expected_revision` (NULL: any); the service turns "no row" into `CONFLICT`
  or `NOT_FOUND` with `domain.FromPGUpdate`. The `revision` itself is counted by a trigger
  (`bump_revision`): every UPDATE of a row of the six revisioned tables is one revision, so a
  query must not write the column, and an UPDATE that should not count as an edit (a cached
  value, a backfill in a migration) has to disable the trigger or live in another table.
- Subtitle import always adds a revision; SRT, WebVTT and Whisper JSON parse (`subtitle.Parse`).
  `subtitle_cue.words` is jsonb that sqlc reads as `json.RawMessage`; go through
  `encodeWords`/`DecodeWords`, because pgx would store a nil Go slice as JSON `null`, not NULL.
  An import's `origin` is
  `IMPORT` or `ASR` (`MANUAL` is refused: only `Edit` writes it), and `model` belongs to the
  revision, so an edit has none.
- `language.alt_codes` holds 3-letter codes, but no query reads it yet.
- The id prefix `ST` is `subtitle_track`.
- Postgres cannot drop an enum value: a migration that adds one rebuilds the type in its Down
  (`00003_languages.sql`, `00008_vidispine_import.sql`).

## Reading media files

`internal/mount` is the one place that turns a copy into a path on this server (`LocalPath`:
`file://` locations only, never outside the base) and opens it (`Copy` picks the first readable
copy of a file). `media` and `scrub` both use it. Media Brain never writes to storage; only the
`scrub-sheets` scenario writes its JPEGs, under the system's temporary directory.

`internal/flows` starts workflows through flows' httpin (`StartScrubSheets`);
`internal/flows/flowstest` stands in for it in tests (e2e's `flowsServer`). `scrub.Service.Flows`
is set only in `app.New`, from `FLOWS_URL`, and in e2e's `probedServices`; without it a request
answers `UNAVAILABLE`.

`scrub.Plan` is the sheet layout decided on 2026-11-11 and `fake.ScrubSheet` draws a sheet with
its comment; flows has its own copy of the plan. A change to the comment's JSON needs a new
`scrub` format number and the same change in flows.

## Config

`internal/config/config.go`: flat fields on `Config`, the env name in a trailing comment. Plain
strings are read in the map loop of `LoadFrom`; booleans with `boolEnv`. A group that must be
complete is checked at the end of `LoadFrom` (`ErrVidispineIncomplete`). `Validate` (AUTH required, `AUTH_USER_GROUP` included,
unless `DEBUG`; `DEBUG` only on a loopback `HTTP_ADDR` unless `DEBUG_ALLOW_REMOTE`) runs only in `app.New`, so CLI commands other than `serve` skip it. New settings
also go in `.env.example` and `AGENTS.md`.

## CLI

`internal/cli/cli.go`: a command must be added to the first `switch` (names that are allowed),
the second `switch` (dispatch), the package comment and the `usage` text. Handlers are
`func(ctx, cfg, args, out) error`, connect to the database themselves, act as `access.System()`,
write results to `out` and return `usageErr(...)` for bad command lines. Flags use
`flag.NewFlagSet` with output discarded. Each command gets a `make` target.

## GraphQL

- One `.graphqls` file per area with `extend type Mutation`; who may call it is a description
  string on the field. Mutations return the object itself (no payload types).
- `gqlgen.yml` binds types to sqlc models and inputs to the services' input structs. A new enum
  value needs an `enum_values` line there.
- `model.AssetConnection` (`internal/graph/model/asset_connection.go`) is written by hand, not
  generated: it carries the filter of its page, so `totalCount` resolves on its own and counts
  only when a query asks for it. A connection that needs a count does the same.
- Resolvers are one line through a helper in `internal/graph/helpers.go`: `one`, `found` (null
  instead of `NOT_FOUND`), `many`, `plain`, `done`. `mask` turns anything that is not a known
  domain error into `INTERNAL`.
- Error codes are the table in `internal/graph/server.go` (`errorCodes`). A new domain error
  needs a line there, or it surfaces as `INTERNAL`. The message of a known error reaches the
  client, so it must not carry internal detail: log that instead.
- Raise an invalid field with `domain.InvalidField("name", ...)` (the API's name for it), an
  existing value with `domain.Exists`, a stale base with `domain.Stale(current, ...)`: the
  presenter copies `field`, `reason` and `currentRevision` into `extensions`. A custom scalar
  returns `domain.Invalid`, because its error reaches the client without passing a service.
- **A list that can grow is a connection.** The schema field takes `first` and `after` and
  returns an `XConnection { nodes pageInfo }`; the service takes the same two, builds a
  `domain.NewWindow`, reads `w.Fetch()` rows (one more than the page, to know whether more
  follow) with `key > after` on the list's one sort key, and returns `domain.Cut(rows, w, key)`.
  The resolver puts `nodes(...)` (`helpers.go`) into the generated connection type. The sort
  key must be unique within the list, or a page boundary can skip or repeat rows.
- Nested fields load through `internal/graph/loaders.go`. A nested list with arguments gets one
  loader per distinct argument value (`keyed`, on `page{first, after}`; `versionsFor`,
  `cuesFor`), over a query that takes the window per parent with `row_number()`
  (`ListAssetVersions`) and a service that cuts per parent (`domain.CutBy`).
- **Every list of objects needs a line in `complexity()`** (`internal/graph/complexity.go`):
  `paged(...)` on the field that returns a connection, `assumed(n)` for a plain list, and for a
  new connection type its `Nodes` and `PageInfo` set to `connectionPart`.
  `TestEveryListHasACost` fails otherwise. `deepQuery` (e2e) must stay under
  `ComplexityLimit`, so give new nested lists in it a small `first`.
- In e2e, a result field of type `nodes[T]` decodes a connection as the list of its nodes; use
  a struct with `Nodes` and `PageInfo pageInfo` when the test is about paging.
- A statement stopped by the request's deadline becomes `domain.ErrTimeout` in `mask`.

## Other systems

Outbound HTTP uses `net/http` directly. The consumer declares a small interface
(`auth.Verifier`, `vidispineimport.Source`) and tests run against a real `httptest` server from a
non-test package that e2e can import: `internal/auth/authtest` (token issuer),
`pkg/vidispine/vidispinetest` (fake Vidispine). Code other projects may import lives under
`pkg/` and must not import `internal/`.

## Tests

- `e2e/main_test.go` starts Postgres (testcontainers), the token issuer, the fake Vidispine and the
  app; `appConfig()` is the app's configuration. Globals: `pool`, `baseURL`, `issuer`, `vsServer`.
- Users: `signIn(t)`, `signInAdmin(t)`, `signInService(t, admin)` (a service account that has
  signed in; `serviceToken(sub, username)` signs another token for one). `tokenFor` and
  `authtest.Issuer.Token` add the group that lets people in. A token that was accepted once
  stays accepted for a minute, so tests of refusal use a token for the first time
  (`refused` in `e2e/service_test.go`); `u.must`, `u.fails(t, code, query, vars)`, `u.sees`,
  `u.isNull`. Builders in `e2e/fixtures_test.go` (`newProgram`, `newProject`, `newClip`, ...);
  `newWorld` in `e2e/access_test.go`. Tests do not run in parallel.
- A new operation is added to: `TestAdminOnlyOperations` or the level tables of
  `TestPermissionLevels`, `TestNoAccessLooksLikeNotFound` when it reads by id
  (`e2e/access_test.go`), and the `asOwner`/`asAdmin` list of `TestDatabaseFailuresAreContained`
  (`e2e/graph_test.go`). In the sweep, `vars` is called before every attempt and must give fresh
  objects when the operation cannot be repeated.
- New nested fields go in `deepQuery` (`TestNestedQueriesAreBatched`).
- CLI: usage and connection-error tables in `internal/cli/cli_test.go`; success paths in e2e
  (`TestAdminCLI`, `TestVidispineCLI`, `TestCLIAgainstDB`). `startApp` and `freshDB` in
  `e2e/devdata_test.go` run a second app or database.
- `TestStoreScenarios` runs every registered scenario; `fake_test.go` `build()` lists every
  builder for the determinism test.
- Coverage (`scripts/coverage.sh`) counts `./internal/...` except generated code. `pkg/` is not
  counted, and has its own tests.

## Dev data

A scenario is an entry in `registry` (`internal/devdata/scenarios.go`) with `Params` and a
`Run(ctx, env, values)` that goes through the services. `internal/fake` builders return service
input structs and never read the clock. A scenario that needs another system uses a stand-in
held in memory (`vidispineItems`).

The debug UI is one file, `internal/devdata/ui/index.html`, over the JSON API in
`internal/devdata/http.go`. The handler sees only the `Backend` interface (`Store` implements
it; `http_test.go` has a fake), so a new debug action is a `Backend` method, a route, a card in
the page, a handler test and a case in `TestDebugAPI` (`e2e/devdata_test.go`). `writeResult`
maps domain errors to HTTP statuses. Every non-GET route is behind `guard` (same-origin and the
`X-Debug-Token` header); in the page, `api()` adds the token to a POST, and tests take it from
`GET /api/token` (`tokenOf`, `debugToken` in e2e). A debug action that changes anything must be a
POST, never a GET.

## Web UI

`web/` is a Nuxt app without server rendering: the build is static files, sign-in stays the
proxy's, and all data comes from `/query` on the same origin. In development the Nuxt server
forwards `/query` to the API (`nitro.devProxy` in `nuxt.config.ts`), and `DEBUG_USER` makes those
requests an administrator's.

- `app/utils/graphql.ts`: the one way to call the API. It throws `ApiError` with the error's
  `code`, `field` and `reason`, so a form shows a refusal beside the field it is about.
- `app/composables/use<Thing>.ts`: the queries and mutations of one area, with their state.
  A page only renders it.
- Components are Ark UI parts styled with Tailwind; the colours and radii are `@theme` tokens in
  `app/assets/css/main.css` (the BCC Media Tools look).
- Code under test imports what it uses (`vue`, composables, components) instead of relying on
  Nuxt's auto-imports, so tests run in plain Vitest without starting Nuxt. `app.vue` and
  `pages/index.vue` are Nuxt wiring only and outside the coverage gate.
- A page under test is listed in `coverage.include` of `vitest.config.ts`, and gets its link in
  `app.vue`.
- `app/composables/usePaged.ts`: a list read one page at a time ("Load more"); a reload drops an
  answer to an older request. `useUsers` and `useAssets` build on it.
- `app/utils/diff.ts` compares two lists by a key (the subtitles page: cues of two revisions), groups
  the result into hunks, and marks the changed words of a hunk (`wordDiff`).
  It is a table of the changed middle, so its memory is bounded by `MAX_CELLS`.
- `make web-check` is separate from `make check`, which does not need Node.
- `components/AccessGate.vue` (in `app.vue`) asks `hasAccess` once and shows a page instead of
  the app to someone who has none, or whose account sign-in refuses.
- `NuxtLink` works in tests through a stub (`test/setup.ts`). A page with a route parameter is
  a thin file that passes the parameter to a component (`pages/assets/[id].vue` →
  `components/AssetView.vue`); the component is what is tested.
- Scrub sheets on the asset page: `utils/scrub.ts` finds a tile for a time (the same rule as
  `scrub.FrameAt` in Go) and places it with percentage background positions, so a tile fills a
  box of any size. `components/ScrubBar.vue` is the strip under the video; `useAsset` polls
  `scrubStatus` while it is `PENDING` and stops in `dispose()`, which `AssetView` calls on unmount.
  The asset list is `components/AssetList.vue`. `pages/assets/index.vue` only turns `?page=` and
  `?size=` into its props (`pageQuery`) and its `navigate` event back into the URL (`toQuery`), so
  reload, back and links keep the page.
  `components/ScrubThumb.vue` is the asset list's hover thumbnail: the list asks for
  `scrubSheets` and passes `coarse()` of them. It sets the sheet as a background only once the box
  is on screen (IntersectionObserver), so a page of 50 rows does not fetch 50 JPEGs up front.
  happy-dom's IntersectionObserver never fires: tests call `onScreen()` from `test/helpers.ts`.
- The asset page (`useAsset`) reuses `readCues` and `grouped` from `useSubtitles`. The preview
  plays from `/media/renditions/{id}`, which the dev server forwards like `/query`.

The Go server serves the build at `/admin/` (`app.baseURL` in `nuxt.config.ts`), from inside the
binary:

- `internal/webui` embeds `internal/webui/dist`, a copy of `web/.output/public` that
  `make web-build` and the `Dockerfile` put there (it is not committed). The embed is behind the
  `webui` build tag, so `go build`, `make dev` and `make check` work without Node and then have
  no `/admin/`. `make build` and the image build with the tag.
- `webui.Handler` answers `index.html` for any path that is not a file, because the routes are
  the browser's. A missing file under `_nuxt/` is a 404 instead. Files under `_nuxt/` are named
  after their content and cached for good, except `_nuxt/builds/`; everything else is `no-cache`.
- The files need no sign-in in the Go server: they hold no data, and the page gets everything
  from `/query`. In a deployment the proxy asks for sign-in before either.
- In development use `make web-dev` (`http://localhost:3000/admin/`), not the embedded build.

## Deployment

`Dockerfile` builds the web UI in a Node stage and then the one binary (migrations, the debug UI
and the web UI are embedded, so nothing else is copied). `deploy/docker-compose.yml` is only the dev Postgres; `deploy/docker-compose.prod.yml`
is the deployment. A new setting that production needs goes in its `environment` block and in
`deploy/.env.prod.example`. Compose substitutes from the shell's environment, so its variables
must not share a name with a dev setting that means something else (`MEDIABRAIN_DATABASE_URL`).

## Docs and Yaak

- `docs/log.md`: newest first, `## YYYY-MM-DD — Title`, then what, why, and what was left out.
- `yaak/`: one YAML file per object, `yaak.rq_<10 characters>.yaml` for a request and `fl_` for a
  folder. Administrator-only requests end in "(admin)". Variables are in the `ev_` file and the
  table in `yaak/README.md`.
