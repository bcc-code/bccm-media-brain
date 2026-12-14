# Log

Newest first. Each entry: what changed, why, and what was left out on purpose.

## 2026-12-14 — Originals on tape without a hash are left out

- An `ARCHIVED` original (on tape) for which Vidispine has no SHA-1 no longer refuses the item.
  The original is left out with a warning; the asset is imported with its version and whatever
  else is usable. Why: the archived items bccm-flows transcribes are refused at the hash check,
  and the transcript needs the asset and its version, not the original.
- No file is recorded without a hash, and none is marked offline: a file without a hash cannot be
  identified. Importing again once Vidispine has the hash adds the master rendition.
- Only this case is exempt. Any other unusable original (still being written, no hash while
  `CLOSED`, no storage) still refuses the item.

## 2026-12-14 — Vidispine import accepts archived files

- A Vidispine file in state `ARCHIVED` is now imported like a `CLOSED` one. Why: the import
  accepted only `CLOSED` and called every other state "still being written", so every archived
  item was refused. That broke bccm-flows' transcription import for whole batches of old
  material, after Whisper had already run.
- Only `OPEN` and `TO_APPEAR` are reported as "still being written". Other states (`MISSING`,
  `LOST`, ...) are refused with their state named.
- Left out: `BEING_READ` and `AWAITING_SYNC` are still refused. Accept them when a real item
  needs it.

## 2026-12-07 — Numbered pages in the asset list

- The asset list shows "1,234 assets", the range on screen, page numbers with Previous and Next,
  and 25, 50 or 100 per page. The page and size are in the URL (`?page=3&size=25`), so reload,
  back and shared links keep them. A page past the end moves to the last one. Changing the size
  keeps the first asset of the page on screen.
- API: `assets(offset:)` and `AssetConnection.totalCount`. Why offset next to the cursor: numbered
  pages need to jump to page N, which a cursor cannot do. The count runs only when asked for.
- Offsets stop at 100 000 (2 000 pages of 50) because Postgres reads every row it skips. The UI
  offers no page past that.
- Left out: search and filters in the list. The API has them; the UI does not yet.

## 2026-12-07 — Scrub thumbnails in the asset list

- Each row of the asset list starts with a thumbnail from the asset's coarse scrub sheet: a frame
  a third of the way in, and moving the pointer across it shows the asset from start to end, with
  a progress line and the time. Leaving shows the frame a third in again. It links to the asset.
- No API change: the list reads the existing `Asset.scrubSheets` and uses the coarse one. The
  sheet loads only when its row is on screen.
- Left out: asking for sheets from the list (opening an asset still does that), the status of
  sheets being made, and the fine sheets, because the coarse sheet is enough at this size.

## 2026-12-05 — Scrub strip on the asset page

- Under the preview, a strip of frames from the coarse sheet. Hovering shows the frame for that
  time with its timecode: the coarse tile at once, then the one-a-second tile once its sheet has
  loaded (each fine sheet is fetched the first time it is needed). Click, drag and the arrow keys
  (Shift for one second, Home, End) seek the video.
- Why a strip of its own: the video's built-in controls cannot show pictures on their seek bar.
- Placeholders: a shimmering strip with "Making the scrub preview…" while flows works (the page
  asks every 15 s and swaps the frames in), a quiet one when there are none or they cannot be
  made. The strip seeks in every state.
- Left out: the strip in the asset list.

## 2026-12-05 — Storage locations and user grants in the web UI

- `/storage`: create, edit and delete storage locations. Why now: making scrub sheets needs a
  location for them, and that should not need the playground.
- Users page: each user's grants under their row, with a form to grant a program, a project or an
  asset (found by `AS-` or `VX-` id) at a level, optionally until a date, and revoke. Grants of the
  user's groups are listed with the group and changed on the group, not here.
- API: `User.grants` (own and through groups, not expired; another user's for administrators only,
  like groups) and `Grant.program`, `project`, `asset`, so a grant shows what it is on.
- Left out: grants for service accounts and groups in the UI, and a search for programs and
  projects (the pickers list up to 500).

## 2026-12-04 — Missing scrub sheets are made when an asset is opened

- Opening an asset page without sheets calls `requestScrubSheets`, which starts flows'
  `ScrubSheetsMediaBrain` through httpin (`FLOWS_URL`, new). Why on opening: generation follows what
  people look at, and nothing runs for assets nobody opens. A background sweep of the catalog was
  left out for now.
- `scrub_request` keeps one request per asset for an hour, so reopening the page starts nothing;
  flows joins a second trigger to the running workflow too (workflow id per asset). After an
  hour without sheets the run is taken to have failed and is asked for again. A request flows
  refuses is forgotten at once. Registering sheets clears it.
- `Asset.scrubStatus` (READY, PENDING, NONE, NO_PREVIEW) for the page. VIEW is enough to ask: it
  is what opening the page does, and it is bounded to one run per asset an hour.
- The page shows the status in the details; it does not poll, and does not show the sheets yet.

## 2026-12-04 — Scrub sheets: registered from flows, served to the browser

- `scrub_sheet`: one JPEG of frames in a grid per row, enough on its own to find the tile for a
  time, so search can point at one sheet (`Asset.scrubFrame(atMs)`). Why one row per sheet and
  not a layout in rendition metadata: a search hit needs one sheet without loading the rest.
- Flows makes the sheets (a workflow that takes an asset id) and writes them to a storage location
  Media Brain has mounted; `setScrubSheets(versionId, [{locationId, path}])` registers them.
  Media Brain only reads: it takes the layout from the JPEG's comment
  (`{"scrub":1,"startMs":…,"intervalMs":…,"frames":…,"columns":…,"rows":…,"tileWidth":…,"tileHeight":…}`),
  checks it against the picture, and hashes the file itself. Why the comment: the sheet describes
  itself and flows cannot send numbers that do not match the picture; the columns are still
  stored, because search and the UI must not open JPEGs to find a frame.
- Administrators only, like every file registration. Sets are replaced whole, in one transaction;
  a sheet never changes, so `GET /media/scrub/{id}` is cached by the browser for a year.
- `internal/mount` now holds the reading of mounted storage that `media` had, for both routes.
- Dev data: `scrub-sheets` draws sheets for an asset of N minutes and writes them under the
  temporary directory.
- Left out: showing the sheets in the web UI, and generating sheets in Media Brain.

## 2026-11-27 — A page for people without access

- `Query.hasAccess`: whether the caller may see anything (administrator, or a grant that has not
  expired, directly or through a group). Why: someone who signed in but was given nothing saw
  empty lists and "forbidden" errors, as if MediaBrain were broken.
- Web UI: `AccessGate` checks it once on load. Without access it says who you are signed in as
  and to ask an administrator; an account refused at sign-in (not in the user group, switched
  off) gets its own page. Any other failure lets the page show its error as before.

## 2026-11-27 — Transcript cues without duration; storage mount for previews

- A Mediabanken transcript with one cue that does not end after it starts was left out whole.
  The import now stretches such a cue (`subtitle.Stretch`): up to the next cue that starts later,
  at most a second, and logs how many. Only the import does this; an edit or an import through
  the API still refuses such a cue, since a person can fix it there. `subtitle.ParseUnchecked`
  reads without the checks so the import can repair first.
- `deploy/docker-compose.prod.yml` bind-mounts `/mnt/isilon` read-only at the same path, so
  `/media/renditions/{id}` can read previews.

## 2026-11-27 — Previews are read from storage, not through Vidispine

- `/media/renditions/{id}` reads the preview's file from its copy on a storage location with a
  `file://` address (the import creates one from Vidispine's `file://` storage method), with
  `http.ServeContent` for ranges. Why: Vidispine is for importing only. Streaming through it made
  playback depend on Vidispine being up and on its one-time URLs, and gave nothing a mounted
  storage does not. The storage must be mounted on the server at the path the address names.
- Which copy: the first of the rendition's video file whose location is online, not known to be
  missing, has a `file://` address on this host and opens as a regular file. None: 503.
- `pkg/vidispine` loses `OpenFile`; the client is back to what the import needs.

## 2026-11-27 — Asset page: steady subtitle boxes

- Every layer on the preview keeps its box, empty or not, full width and at least two lines
  high, with the tag in a fixed column: the boxes jumped whenever one line changed length.
- Differing words are tinted instead of underlined with a wavy line, which read as spelling
  mistakes, and marking them is off until switched on: against a layer 1 between cues, or one
  whose cues are timed differently, nearly every word was marked.
- A cue repeated with the same text over the one before (whisper.cpp does this) is shown once.

## 2026-11-27 — Asset page: preview with up to three subtitle revisions

- **Web UI:** an asset page at `/admin/assets/{id}`, opened from the asset list. It plays the
  preview and shows up to three subtitle revisions on it at once, from any track and any
  revision (`subtitleTracks(history: true)`), so the output of different speech recognition
  models can be compared on the picture. Each layer has its own colour (white, yellow, sky; they
  differ in lightness too) and a tag with language, revision and model. Words of layers 2 and 3
  that differ from layer 1 at that moment are underlined (`wordDiff`). Beside it: the asset's
  fields, projects, versions with their renditions, and the metadata. Without a playable
  preview, a timeline stands in for the video so the subtitles can still be compared.
- **`GET /media/renditions/{id}`** serves a preview (since read from storage, see above). It streamed
  the file from Vidispine (`/API/storage/file/{id}/data`, the Vidispine file id in the
  rendition's `metadata.vidispine.fileId`), passing a byte `Range` on so the video can seek.
  Signed in like `/query`; anyone who may view the asset may watch; only an `encode` rendition
  with purpose `preview` that came from Vidispine is served, anything else is 404, as is a
  rendition the caller may not see. Vidispine failing or not configured is 503. Why a proxy:
  the browser cannot reach Vidispine, which needs credentials, and its one-time URLs name a host
  the browser does not know. Why no `/query` deadline: a video streams as long as it is watched.
- Dev data: `subtitle-revisions` imports the transcript from up to four models (`models`, default
  3), each hearing the same speech a little differently (`fake.Retranscribed`), and the edits
  change that speech rather than replace it with unrelated text.
- Left out on purpose: previews from anywhere but Vidispine, the scrubbing sprite sheets
  (decided 2026-11-11, still to be built), editing the asset on this page, and marking words a
  layer leaves out (only words it adds or changes are underlined).

## 2026-11-27 — Vidispine: redirects stay on the configured host

- Against the real Vidispine every transcript was left out: `GET /API/storage/file/{id}/data`
  redirects to `/APInoauth/...` on Vidispine's own idea of its address (`localhost:8080`), so the
  client asked MediaBrain itself and got its 404. The client now follows a redirect on
  `VIDISPINE_URL`'s scheme and host. This also keeps a redirect from sending a request anywhere
  else. The fake server redirects the same way, so the tests cover it.

## 2026-11-27 — Vidispine: preview, Mediabanken transcript, re-import from the web UI

- An import also takes the `lowres_watermarked` shape as the preview (an `encode` rendition with
  purpose `preview`) and `Transcribed_Subtitle_SRT` as a subtitle revision (`nb`, `ASR`, source
  `Mediabanken`, the SRT file attached as its source). Both are extras: one that cannot be used
  is left out and logged, not a reason to refuse the item.
- `refreshFromVidispine` is now a re-import: besides the metadata it adds what the asset lacks
  (an original that a placeholder got since, the preview, a new transcript as the next revision).
  It replaces nothing, so edits and existing files are safe.
- `subtitle_track.model` is now `source` (migration 00019): one field for where the text came
  from, a model or a system. GraphQL has `source` on the track and on `importSubtitles`; `model`
  stays as a deprecated alias both ways so existing clients keep working.
- `pkg/vidispine`: `ReadFile` reads a file's content with a size limit; the fake server serves it.
- Web UI: the Assets page has an "Import from Vidispine" panel (administrators): a `VX-…` id is
  imported with a type and optional project, or re-imported when it was imported before.
- Left out on purpose: replacing a changed original or preview, other shape tags, and reading
  the transcript's language from Vidispine (it is always Norwegian today).

## 2026-11-27 — Web UI: user manager and asset list

- **Users** page (`/admin/users`, administrators): people only, searched by name or email, with
  "Load more"; make an administrator or not, switch off or on, and see each person's groups.
- API: `users(filter: {kind, search})` (search is a case-insensitive substring of name or email);
  `User.groups` through a dataloader (others' groups for administrators only);
  `setUserActive` for people, audited as `user.set_active`. It refuses your own account
  (`INVALID_INPUT` on `user`), so an administrator cannot lock themselves out, and does not take
  service accounts, which keep `setServiceAccountActive`. Same one-minute cache as before.
- **Assets** page (`/admin/assets`, anyone): the existing `assets` query, newest first, 50 per page.
  It is now the start page, since everyone may open it.
- Left out on purpose: adding people before they sign in, editing groups (they come from the
  identity provider), and filtering or opening assets from the list.

## 2026-11-25 — Word timing on subtitle cues

- `importSubtitles` takes `format: JSON`: the Whisper JSON the transcriber writes
  (`transcript.json`, segments with times in seconds). Each segment becomes a cue, and its
  `words` are kept in a new nullable `subtitle_cue.words` jsonb column, in milliseconds.
  `SubtitleCue.words` reads them (null when the source had none); `export(format: JSON)` writes
  the same layout back, so a transcript survives a round trip.
- Word timing is secondary, so it is one jsonb column, not a table: nothing searches by word
  time yet. Words are validated (text, `0 <= start <= end`, confidence in [0, 1], at most 1000
  per cue) but not held to their cue: Whisper's word bounds often overhang the segment.
- Both spellings are read: the transcriber's `text`/`confidence` and openai-whisper's
  `word`/`probability`. Blank segments and blank words are skipped, as the transcriber does.
- `editSubtitles` keeps the words it is sent per cue and stores none for cues sent without
  them; whether a text change invalidates the timing is the editor's call.
- Dev data: `subtitle-revisions` starts from a JSON transcript with words; `edge-cases` has a
  zero-length word and one that overhangs its cue.
- Left out on purpose: showing words in the web UI, and reading WebVTT inline timestamps
  (`<00:00:01.500>`), which still end up in the cue text as written.

## 2026-11-25 — Web UI: a 401 reloads the page

- When `/query` answers 401 (no token, or an expired one), the web UI reloads the page, so the
  proxy can send the browser through sign-in again. Before, a page left open past its session
  only said "Not signed in".
- At most one reload per 30 seconds, remembered in session storage. A 401 that a reload does not
  cure (a misconfigured proxy, a debug server with no user chosen) shows its error instead of
  reloading forever. Without session storage it does not reload.
- 403 does not reload: the person is signed in but not let in, and signing in again would not
  change that.

## 2026-11-24 — Subtitles page: delete a revision

- "Delete revision" removes the shown revision through the existing `deleteSubtitleTrack` (one
  `SubtitleTrack` is one revision). It asks once more inline before it deletes, then shows the
  newest revision left. The other revisions and tracks stay.
- It is offered only when the asset's `myLevel` is `DELETE` or `ADMIN`; the API checks again.
- Left out on purpose: deleting a track's only revision. That would remove the whole track, so the
  button is disabled there (the API still allows it). A revision someone else already deleted
  (`NOT_FOUND`) is dropped from the list instead of reported.
- The next revision's `parentId` becomes null when its parent is deleted (`ON DELETE SET NULL`),
  and deleting the latest lets the next edit or import reuse its number.

## 2026-11-23 — Subtitle comparison side by side, word by word

- Comparing two revisions now shows the older one on the left and the newer on the right. Each run
  of changed cues is put next to its replacement, and the words that differ are marked. A
  one-word ASR correction ("Oskar" → "Oscar") used to be a whole removed cue and a whole added
  cue, often far apart, and the reader had to spot the word by eye.
- The words of cues that overlap in time are compared as one sequence (`wordDiff` in
  `web/app/utils/diff.ts`), so a cue that was split or merged, or a word that moved into the
  next cue, is not a change.
  Whitespace is compared as one space, so re-wrapping a line marks nothing.
- With "Ignore timing", a cue whose text matched but whose times moved shows its timecodes marked.
- The revision pickers and the two column headers name the model of a revision that has one
  (`nb-whisper-large` …), since revisions of one ASR origin differ mostly by model.
- A `VX-…` legacy id on the asset card links to its item in MediaBanken
  (`https://vault.bcc.media/item/VX-…`, new tab).
- Changed cues are lined up by time: cues of the two sides that overlap share rows, and a cue
  with nothing at its time on the other side gets a row of its own (an ASR run that skipped a
  song). Laying a run out by position put 12:20 next to 18:36. Words are compared only between
  cues that overlap: a run can span most of a transcript, too long to compare word by word.
- Timecodes are marked only on a row whose text is the same on both sides.
- "Download SRT" saves the shown revision through the API's `export(format: SRT)`, as
  `<asset>-<language>-<kind>-r<revision>.srt`. SRT has no speakers, so they are left out.

## 2026-11-23 — Web UI: browse an asset's subtitles and compare revisions

- `/admin/subtitles` takes an asset id or a legacy id (a Vidispine `VX-…`), lists the asset's
  subtitle tracks (one per subtitle rendition: language and kind) with every revision, and shows
  the cues of the chosen revision. There was no way to look at a revision's text, or at what an
  edit or a new ASR run changed, short of writing GraphQL by hand. No API change: the page uses
  `asset`, `assets(filter: {legacyId})`, `subtitleTracks(history: true)` and `cues`.
- "Compare with" shows the difference between two revisions of a track, cue by cue, always from
  the older to the newer: removed cues, added cues, and the unchanged ones between them unless
  "Changes only" is on. A cue is unchanged when its times, text and speaker are; "Ignore timing"
  leaves the times out, since a new ASR run moves most of them by a few milliseconds.
- A legacy id is not unique, so several assets can match; the page then lists them to pick from.
- The diff is computed in the browser (`web/app/utils/diff.ts`), on cues the page has already
  read. Revisions never change, so each one's cues are read once per visit.
- Left out: differences inside a cue's text (an edited cue is one removed and one added row),
  editing, export, a link that opens a given asset, and comparing across tracks.

## 2026-11-20 — The service accounts page changes who is an administrator

- The first account made on the deployment was created without the administrator flag, and
  the page had no way to change it. The Role column is now a switch. It calls `setUserAdmin`
  with the account's id, which already worked for service accounts; an e2e test now holds
  that, since the page depends on it. No API change.
- Left out: giving an account grants from this page. The API lists grants per object, not per
  account, so the page could add a grant but not show or remove the ones an account has.

## 2026-11-20 — Tokens of authentik's forward auth are accepted (HS256)

- The first deployment refused every request with `invalid token: malformed`. authentik's
  proxy provider cannot have a signing key: it signs `X-authentik-jwt` with the provider's
  client secret (HS256) and its key URL answers `{}`. MediaBrain accepted asymmetric
  algorithms only, so sign-in through forward auth, the documented setup, could not work.
- `AUTH_HS256_SECRET` (the client secret, at least 32 characters) makes the verifier accept
  HS256 tokens signed with it. It stands in for `AUTH_JWKS_URL`, which is now optional; with
  both set, both kinds of token are accepted. A token that names HS256 is checked against the
  secret only, and without the setting HS256 is refused as before.
- The cost, accepted: the secret signs as well as verifies, so reading it from MediaBrain's
  environment is enough to sign in as anyone. The alternative was an OAuth2/OpenID provider
  with the web UI doing the sign-in itself, a much larger change.
- The refusal in the log now says why a token could not be read: the algorithm that is not
  accepted (quoted and cut to 20 characters, since the caller chooses it), or that the value
  is no JWT. The client still gets `unauthorized` and nothing else.
- `LOG_LEVEL=debug` logs what a refused token said beside what was expected (issuer,
  audience, expiry, subject, groups), never the token. The first deployment had the right
  secret and the wrong issuer, and the refusal alone did not say what the token carried.
- Machine clients, found while setting up the same deployment: a token fetched without
  `scope=openid profile email` has no `groups` claim and is refused. The Yaak workspace now
  signs in with HTTP Basic credentials (the account's app password), which authentik's proxy
  turns into a token itself, and every folder inherits that one setting. Both ways in are in
  `docs/security.md`.
- Left out: a proxy provider of MediaBrain's own. The shared domain-wide one still means every
  app behind it sees tokens that are valid here (see `docs/security.md`).

## 2026-11-20 — A web UI starts: the service accounts page

- `web/` is now a Nuxt app (static, no server rendering) with Tailwind and Ark UI. Its first
  page lists service accounts with their sign-in state and role, switches one off or on, and
  creates one (optionally from a user that signed in as a person). It uses the existing
  `serviceAccounts`, `createServiceAccount` and `setServiceAccountActive`; the API is unchanged.
- Why this page first: it is the part of permission management that is complete in the API.
  Grants and users need more from it (names on grants, inherited grants, a user search).
- The look is the BCC Media Tools design system's tokens, written as Tailwind theme values.
- Tests: Vitest with a 90% coverage gate over the API client, the composable, the form and the
  page (`make web-check`).
- The build is embedded in the binary and served at `/admin/` (`internal/webui`), so the page and
  `/query` share an origin behind the same proxy and there is one thing to deploy. The embed is
  behind the `webui` build tag: `make build` and the image use it, while `go build`, `make dev`
  and `make check` need no Node and have no `/admin/`. `/admin` rather than `/` because the
  playground is at `/`, and other pages will follow.
- Left out: the other admin pages, a light theme, browser tests, and `make check` running the
  web checks. "Waiting for first sign-in" is
  worked out in the page from `externalId` (`service|...`), the same rule as `access.Pending`;
  a field on `User` would be the better source.

## 2026-11-20 — Subtitle imports record their origin and model

- bcc-media-flows imports Whisper transcripts, and they arrived as `IMPORT` with no trace of the
  model. `ImportSubtitlesInput` now takes `origin` (`IMPORT`, the default, or `ASR`) and `model`
  (e.g. `nb-whisper-large`, at most 200 characters, blank means none), and `SubtitleTrack` has
  `model`. Migration `00017` adds the nullable `subtitle_track.model` column.
- `MANUAL` is refused on import with an invalid `origin`: only `editSubtitles` writes manual
  revisions, so the origin keeps telling a person's edit from a machine's text. Each revision
  keeps its own model, and an edit has none.
- Dev data: `subtitle-revisions` starts from an ASR transcript, and `edge-cases` has an ASR
  track whose model name is as long as allowed.
- Left out: a list of known models (the caller names its model freely), and filtering tracks
  by origin or model.

## 2026-11-17 — Service accounts sign in with the identity provider's token; two groups decide who gets in

- MediaBrain issued its own tokens (`mbs_...`) for machine clients, a second credential system
  beside authentik. A machine that came with an authentik token instead was auto-created as a
  person with no grants, which is how the `flows` account met `FORBIDDEN` everywhere. Machine
  clients now sign in with the same JWT as people, and MediaBrain holds no credentials.
- Two groups decide who is let in. `AUTH_USER_GROUP` (required): people, created at their
  first request with no permissions. `AUTH_SERVICE_GROUP` (optional): machine clients, which
  must match a service account created in advance. A token with neither is refused with 403
  and writes nothing. Before this, everyone who could pass the shared forward auth became a
  user.
- A service account is created under its authentik username and bound to the token's `sub` at
  its first sign-in; an account that already signed in as a person is converted in place
  (`createServiceAccount` with `user`, `service create -user`). The rule that a service
  account cannot make administrators or service accounts stays.
- **Breaking:** `createServiceToken`, `revokeServiceToken`, `serviceTokens` and their types are
  gone from the API, `service token` and `service revoke` from the command line, and
  `AUTH_SERVICE_HEADER` from the settings. The `service_token` table is dropped (migration
  `00016`); existing service accounts stay and sign in by name. A deployment must set
  `AUTH_USER_GROUP` or the server does not start. Audit records no longer carry `token`.
- From the self-review: the first sign-in of a service account is audited
  (`service_account.first_sign_in`, with the subject that took it); an administrator cannot
  convert their own account; the server refuses one group named for both roles.
- What an account may do is unchanged: grants and `is_admin`. Left out: roles narrower than
  administrator for machines (an ingest tool still has to be one), telling machines from
  people by anything but the group, and a way to delete a service account (switch it off).

## 2026-11-17 — Sign-in settings follow authentik's forward auth

- The proxy is now known: Traefik with authentik's forward auth. It sends the user as plain
  `X-authentik-*` headers and as a signed JWT in `X-authentik-jwt`. MediaBrain keeps verifying
  the JWT and reads nothing else, so `AUTH_HEADER` now defaults to `X-authentik-jwt` (was
  `Authorization`). Nothing else in the code changed: issuer, audience, key set and the
  `groups` claim were already what authentik's token needs.
- Why not the plain headers: they are only as good as the network path, and machine clients
  need a route around the forward-auth middleware, on which anyone could write them. A test
  holds that they sign nobody in.
- `security.md` has the authentik values for the `AUTH_*` settings and what domain-wide
  forward auth means: everyone who may open any app behind the middleware becomes a user
  here, without grants.
- Left out: reading `X-authentik-meta-jwks` (the key URL stays configuration), honouring
  `email_verified`, and an OIDC login of MediaBrain's own.

## 2026-11-12 — Paged lists are connections with cursors

- Every list that can grow returned a bare array with `limit` and `offset`. Nothing said that
  a list was cut: an editor that read 500 of 800 cues and saved would have replaced the track
  with those 500. Offsets also shifted when rows were added, so the last asset of one page came
  back as the first of the next (system review, finding GQL-11). The eight paged fields now
  return `{ nodes pageInfo { hasNextPage endCursor } }` and take `first` and `after`:
  `assets`, `files`, `users`, `programs`, `projects`, `Asset.versions`, `Program.projects`,
  `SubtitleTrack.cues`.
- **Breaking API change**, made now because nothing outside this repository uses the API:
  `limit` and `offset` are gone, and each of those fields has a new return type. The Yaak
  requests and the examples in `api.md` are updated.
- A cursor is the sort key of the last item (id, code, version number, cue sequence), encoded
  so that clients treat it as opaque. Each list already sorted by a unique key, so no query
  changed its order; `OFFSET` became `key > after`, and one extra row is read to know whether
  a next page exists. Nested lists still load in one statement per batch.
- Cost is unchanged for the same data: the connection field counts its selection once per
  item, `nodes` adds nothing. `pageInfo` adds its fields once per item, not once per page:
  gqlgen ignores a cost lower than the selection's.
- Left out: a total count, paging backwards, and choosing the order. The short nested lists
  (renditions, files, hashes, copies, links, subtitle tracks) stay plain lists; subtitle track
  history is still unpaged and can grow with every edit. `editSubtitles` does not check that
  the caller had read the whole track: a client must page until `hasNextPage` is false.

## 2026-11-12 — Audit records name the request and the client

- An audit record said who changed what, but not with which request or from where, and the
  request log's `remote` is the proxy (system review, finding SEC-08). Every request now has
  an id, returned as `X-Request-Id` and written as `request` on its request line and on the
  audit records and refusals it causes, with `client`, the address it came from. The request
  line of `/query` also names the `user` and `token`.
- New setting `AUTH_CLIENT_HEADER`: the header in which the proxy reports its client. Read
  only from a trusted proxy, only recorded. Unset, `client` is the peer.
- The id is made here and one sent by the caller is ignored: a caller could otherwise reuse an
  id to blur which request did what.
- Left out, by decision: logging `NOT_FOUND` answers. Trying ids one has no access to stays
  invisible in the log. Also left out: an append-only store for audit lines; the log remains
  the only copy.

## 2026-11-11 — A pool size chosen on purpose, and nothing waits without end

- The pool was pgx's default, the CPU count and at least 4, while one GraphQL request runs
  several statements at once: on a 2-CPU container one deep query filled it (system review,
  finding PERF-07). It is now 16 unless `DATABASE_URL` says `pool_max_conns`.
- Every connection sets `statement_timeout` (35 s) and
  `idle_in_transaction_session_timeout` (1 min). A request already had its 30 s deadline; the
  sweeper and the CLI had none. The sweep also gets 30 s of its own, so one that waits on a
  lock gives its connection back.
- `/healthz` waits at most 2 s for the database and then answers 503. It pinged through the
  same pool with no limit, so a full pool made the probe hang.
- Left out: a load test. 16 is a judgement, not a measurement; the review's suggestion stands
  (the deep query at 20 requests a second with the pool at 4 and at 16, watching
  `pool.Stat().EmptyAcquireCount()`). Splitting liveness from readiness: one endpoint that
  always answers in 2 s was enough for the failure described.

## 2026-11-11 — Every error has a code, and says what a client acts on

- **Code.** A `Date` or `Time` that could not be read answered with a message and no
  `extensions` at all, against what `api.md` promised (system review, finding GQL-05). The
  scalars now return `INVALID_INPUT` (`Time` is gqlgen's own, wrapped). The presenter answers
  `INTERNAL`, and logs the cause, for anything else that arrives without a code, so the
  promise no longer depends on each error's origin. gqlgen's three codes for a request that
  never reaches a service are in the error table.
- **Detail.** `CONFLICT` meant a stale revision, a value already taken, a delete blocked by
  references or a superseded subtitle revision, told apart only by the English message; an
  `INVALID_INPUT` did not name the field (finding GQL-06). `extensions` now has `reason`
  (`STALE_REVISION`, `ALREADY_EXISTS`, `IN_USE`), `currentRevision` for the stale case and
  `field`. They ride on a typed domain error (`domain.Detail`), not on the message, and the
  codes are unchanged, so nothing a client relied on moved.
- A reference to something that does not exist names its field from the foreign key's name
  (`asset_type_id_fkey` on `asset` is `typeId`): the API names fields after columns.
- Left out: the field behind `ALREADY_EXISTS` (a unique constraint can span columns, and its
  name does not say which input was the taken one); a `field` for errors about several fields
  or about subtitle content; the conflicts of file registration, which stay without a reason.

## 2026-11-11 — Origin columns named for what they hold, copies know their age

- `asset_project.linked_by` and `asset_group_member.added_by` held an origin (folder or manual;
  rule or person), while `*_by` names a user everywhere else. They are now `link_origin` and
  `member_origin` (system review, finding DB-13; migration `00015`). **API change:**
  `AssetProjectLink.linkedBy` is now `linkOrigin`. Renamed rather than kept beside the new
  name because nothing outside this repository uses the API yet.
- `file_copy.created_at` (`FileCopy.createdAt`): when a copy was registered. Existing rows take
  the time from their id, which starts with its creation time.
- `subtitle_track.language` is a copy of its rendition's language, and `updateRendition`
  changed only the original. A trigger on `rendition` now carries the change to its tracks,
  and the migration brings existing tracks back in line.
- Left out: the other timestamp names (`computed_at`, `added_at`, `granted_at`,
  `refreshed_at`) say what happened and stay; `user_group` and `rendition_file` still have no
  `created_at`; dropping `subtitle_track.language` instead of syncing it would change every
  track query and the loaders for no gain to a client.

## 2026-11-11 — The database counts revisions

- `revision` was incremented by each UPDATE statement that remembered to; the codebase guide
  had to warn that a new query must do it too. One that forgot, or a fix by hand in psql, left
  the counter where it was, and an update based on the old row was then accepted (system
  review, finding DB-09). Migration `00014` adds a `bump_revision` trigger to program, project,
  asset, asset version, rendition and storage location, and the queries no longer write the
  column. The check stays the UPDATE's own `WHERE revision = ...`, which sees the old value.
- Asset version, rendition and storage location get `updated_at`, kept by the same trigger as
  elsewhere, and `updatedAt` in the API. Rows that existed start at their `created_at`.
- A consequence to know: every UPDATE of such a row now counts, also one that changes nothing
  and one the database makes itself (`ON DELETE SET NULL` on `asset_version.created_by`).
  Before, only the statements that said so counted.
- Left out: comparing old and new row to skip an UPDATE that changes nothing. A full
  replacement with the same values counted as an edit before, and still does.

## 2026-11-11 — Indexes for what a delete looks up

- Deleting a file or a subtitle track makes the database find the rows that point at it, once
  per deleted row. `subtitle_track.parent_id`, `subtitle_track.source_file_id` and
  `timeline.source_file_id` had no index, so each lookup read the whole table, and
  `subtitle_track` gets a row per edit (system review, findings DB-06 and PERF-06). Migration
  `00013` adds partial indexes (`WHERE ... IS NOT NULL`: most rows have no parent or source file).
- `TestDeletedTablesAreReferencedThroughIndexes` reads the catalog and fails when a foreign key
  to a table the API deletes from has no index on the referencing column.
- Left out: the `created_by`, `granted_by` and `added_by` columns that point at `app_user`.
  Users are never deleted. Not measured: the gain was not timed on a large table.

## 2026-11-11 — An email is unique whatever its case

- `app_user.email` was unique as written but looked up with `lower()`, so `Ann@x.org` and
  `ann@x.org` could be two accounts and a grant by email, or `admin grant <email>`, went to
  whichever the lookup returned first (system review, finding DB-04). Sign-in checked before
  writing; creating a user did not, and two first sign-ins at once could both pass the check.
  Migration `00012` replaces the constraint with a unique index on `lower(email)`. The lookup
  now uses that index: before, every sign-in that missed the cache and every grant by email
  scanned the table.
- Where accounts already share an address, the migration leaves it with the oldest and clears
  it on the others: what sign-in does with a token that brings another account's address. The
  cleared addresses are not kept anywhere, so the down migration does not restore them.
- Left out: two first sign-ins at the same moment with the same address in different case. The
  database now refuses the second one, which answers `INTERNAL`; signing in again works, and
  that account is then stored without the address. `citext` was not used: it needs an
  extension for what one index does.

## 2026-11-11 — Queries have a cost, a deadline and paged nested lists

- **Cost.** The limit of 2000 selected fields counted a list as one field, so
  `assets(limit: 500)` with unpaged nested lists passed it while asking for hundreds of
  thousands of rows (architecture review, finding 08). A list now costs its selection once per
  item it may return, and the limit is 1 000 000: enough for one asset with everything down to
  its cues (543 560) or 100 assets with versions, renditions and files (860 201), not for 500
  assets with those three levels (4 301 001). Lists without a `limit` count with an assumed
  size. The cost assumes full lists (50 versions per asset by default), which real data is far
  from; a limit of 250 000 was tried first and refused the single-asset query above.
- **Deadline.** A `/query` request is stopped after 30 seconds through its context, and answers
  `TIMEOUT`. A new code rather than `UNAVAILABLE`: that one says another system did not answer
  and trying again may help; here the same request will be too slow again. The HTTP read
  timeout never stopped a statement that was already running.
- **Paging.** `Asset.versions` and `Program.projects` take `limit` and `offset`, per parent,
  still one statement per batch. Without arguments they return 50 versions and 200 projects:
  a client written before the arguments existed keeps getting everything unless an asset has
  more than 50 versions or a program more than 200 projects.
- Left out: paging renditions, files, hashes and copies (short by nature; they count with an
  assumed size, so the cost of a query over them is an estimate, not a bound), a limit on the
  size of the answer in bytes, per-user rate limits, and a load test at production scale: the
  numbers come from arithmetic, not from measurement. A query with very many aliased fields is
  still parsed and validated before its cost is known; the 8 MB body limit is what bounds that.

## 2026-11-11 — Updates can name the revision they were based on

- Program, project, asset, asset version, rendition and storage location have a `revision`
  that every update of their own fields increments, and each `update...` mutation takes an
  optional `expectedRevision`. A stale one is refused with `CONFLICT` and changes nothing. Why:
  updates replace every field, so two people editing the same object overwrote each other
  without either noticing (architecture review, finding 09). Subtitle edits already refused
  stale revisions; this is the same rule for the rest.
- The check is the UPDATE's own `WHERE revision = ...`, not a read followed by a write, so of
  several edits sent at once on one revision exactly one is accepted.
- `expectedRevision` is an argument, not an input field: the inputs are shared with `create...`
  and bound to the services' input structs. It is optional, so existing clients keep working
  with last-write-wins; an interactive client should always send it.
- Left out: patch inputs that tell "left out" from "cleared". Full replacement stays, now
  spelled out on every `update...` mutation (an omitted optional field is cleared, an omitted
  status becomes `PLANNED` / `DRAFT`). Changing that is a redesign of the API's inputs that
  has not been decided. Also left out: making `expectedRevision` required, and revisions on
  files, copies, grants and users, which have no full-replacement update.

## 2026-11-11 — The audit log records what happened

- Services now write `audit: change` after a successful write (`access.Audited`), with the
  actor, an action name, the target and the details that matter: a grant's scope, recipient,
  level and expiry, the new value of `is_admin`, a service token's account and expiry. Why: the
  log was written by a GraphQL hook before the mutation ran, so it recorded attempts, looked
  the same for success and failure, kept only top-level `id` arguments (nothing of a grant's
  input, nothing for `setUserAdmin`), and missed the command line (architecture review,
  finding 10).
- The hook (`audit: mutation`) is gone; `audit: denied` stays where it was, in the error
  presenter, because only the API can be refused: the command line acts as the system.
- A transaction over several services holds their records until it commits
  (`access.HoldAudit`), so a rolled-back Vidispine import logs nothing.
- Left out: an audit table (the log is the only store, so retention is the log pipeline's),
  a request id to tie the records of one operation together, refusals that look like
  `NOT_FOUND`, and dev-data scenarios, whose records are dropped on purpose.

## 2026-11-11 — Asset access expires by the clock, not by the sweeper

- `asset_access` now has one row per principal, asset and level with `expires_at`, and every
  read of it (`AssetLevels`, `FileLevels`, `ListAssets`) checks that against `now()`. Why: the
  table held only the highest level, so expired access lasted until the sweeper rebuilt it: a
  minute when it worked, indefinitely when it kept failing, and from start until the first
  sweep (architecture review, finding 05).
- One row per level, not one row with the highest level and its expiry: when an EDIT grant
  runs out, a VIEW grant that does not must count again without a rebuild. A level's
  `expires_at` is the latest end among the grants giving it, NULL if any of them is permanent.
- Migration 10 rebuilds the table in SQL; `TestAssetAccessExpiryMigration` checks that it gives
  what the service's refresh gives, and that Down collapses it again.
- The sweeper stays as cleanup and now also runs once at start.
- Left out: a view that hides expired rows, so that a new query could not forget the check.
  The debug UI's reset and stats read every table in `public`, and a view there needs care.
  The rule is written next to the queries and in `security.md` instead. Also left out:
  monitoring of the sweeper, which no longer guards anything.

## 2026-11-11 — Machine clients: service accounts and service tokens

- Another system can now call the API as itself. An administrator creates a **service account**
  (`createServiceAccount`, or `mediabrain service create`) and a **token** for it
  (`createServiceToken`, `mediabrain service token`); the system sends
  `Authorization: Bearer mbs_...`. Details in [security.md](security.md#machine-clients).
- *A service account is an `app_user` of kind `service`*, not a table of its own. Grants, groups,
  `created_by` and every permission query work for it without a change, and there is one kind of
  principal to reason about.
- *MediaBrain issues the tokens*, rather than accepting client-credentials tokens from the
  identity provider. It needs nothing from the identity provider, and expiry, revocation and
  "last used" are in one place. `ServiceSignIn` sits behind `auth.Users`, so identity-provider
  tokens can be mapped to the same accounts later.
- *Only the SHA-256 of a token is stored.* A token is 256 random bits, so a slow password hash
  would protect nothing and cost every uncached request.
- *Machine requests still come through the auth proxy*, which has to pass them on; MediaBrain
  checks the token. `AUTH_SERVICE_HEADER` (default `Authorization`) is for proxies that keep
  `Authorization` for themselves.
- *A service account cannot manage credentials or administrators*, even as an administrator
  (`access.RequirePersonAdmin`), so a leaked token cannot make itself permanent. `setUserAdmin`
  now follows the same rule.
- Dev data: the `access` scenario creates the accounts `ingest` (administrator) and `reader`
  (view on project 1) and prints a token for each; the debug UI marks service accounts.
- Left out: roles narrower than administrator for machines (an ingest tool is an administrator
  because registering files is), scopes per token, rate limits per token, identity-provider
  tokens, and anything outbound (webhooks, events).

## 2026-11-11 — An asset no longer lists links to hidden projects

- `asset.projects` leaves out links to projects the caller may not see. Why: only the nested
  `project` was filtered, so someone with a grant on just the asset still read the hidden
  project's id, the link's role and when it was made (architecture review, finding 06). That
  contradicted the rule that an asset grant does not reveal its project.
- The visibility rule is not copied: `asset.Service.LinksFor` asks `ListVisibleProjects`, the
  same query the project lists use, at the cost of one more statement per batch.
- `AssetProjectLink.project` stays nullable in the schema so clients do not break.
- Left out: `unlinkAssetFromProject` still needs only `EDIT` on the asset, and
  `AssetFilter.projectId` still filters by any project id. Both tell someone who already knows
  a hidden project's id whether an asset they can see is linked to it; ids cannot be guessed.

## 2026-11-11 — The user cache ends with the token

- A cached user is now forgotten when its token stops being accepted (`exp` plus the verifier's
  30 s leeway), or after one minute, whichever comes first. Why: a cache hit skips verification,
  and the entry did not know the token's expiry, so a token verified just before it expired
  kept working for up to a minute more (architecture review, finding 03).
- `access.Identity` carries `Expires`, set by the verifier. An identity without it is not cached:
  nothing says how long it holds.
- Left out: the one-minute delay before a change to `is_admin`, `active` or group membership
  applies is unchanged and documented. A withdrawn signing key also still works from the cache
  for up to a minute.

## 2026-11-11 — Signing keys are trusted for a bounded time

- The JWKS cache now has a maximum age of 5 minutes: an older key set is fetched again before
  any key in it is used. Why: a key the verifier already knew was trusted until the process
  restarted or some token happened to name an unknown key, so withdrawing a compromised key at
  the identity provider did not stop its tokens (architecture review, finding 02: a day-old
  cache accepted a key the endpoint no longer listed).
- When the refresh fails, the cached keys stay in use for up to 1 hour after they were fetched,
  with a warning per failed attempt; after that tokens are refused until a fetch succeeds. Why:
  a short outage of the identity provider should not sign everyone out, but an attacker who can
  keep the endpoint unreachable must not keep a withdrawn key alive.
- Fetches are at least 10 s apart, failed ones included (before, every request retried a
  failing endpoint), and the cache mutex is no longer held during the request: one caller
  fetches, the others wait for its result, and a caller that gives up does not cancel it.
- The verifier's clock can be replaced in tests (`internal/auth/verifier_cache_test.go`).
- Left out: settings for the two limits (constants until someone needs other values), and
  refreshing in the background before the cache expires (one request in five minutes waits for
  the fetch). The one-minute user cache still serves a token past its expiry; that is finding
  03 and a separate change.

## 2026-11-11 — Attaching a file needs DOWNLOAD_ORIGINAL on it

- `attachFile`, and `importSubtitles` with a `sourceFileId`, now need `DOWNLOAD_ORIGINAL` on the
  file, not just sight of it (`access.RequireFileReuse`). Why: a file's level is the highest
  over every asset that uses it, so someone with `VIEW` on asset A and `EDIT` on asset B could
  attach A's file to B and then read its storage paths, and so could everyone else with
  download rights on B (architecture review, finding 01).
  `TestAttachingAFileNeedsDownloadOriginal` reproduces it.
- A file the caller cannot see is still `INVALID_INPUT`; one they can only view is `FORBIDDEN`.
- Left out: who may widen a file's audience at all. Someone with download rights on a file can
  still attach it to an asset whose other users had no access to it. Whether that needs a
  right of its own (or grants on files) is an open policy decision.

## 2026-11-11 — Debug mode stays on the developer's machine

From the architecture review (finding 04, "development defaults expose privileged services").

- The example setup listens on loopback: `HTTP_ADDR=127.0.0.1:8080` in `.env.example`, and the
  dev Postgres is published as `127.0.0.1:5432`. Why: with `DEBUG=true` and `DEBUG_USER` every
  request is an administrator, `/debug/api/reset` wipes the data, and the database password is
  in the repository; all three were reachable from the local network.
- With `DEBUG=true` the server refuses to start on a non-loopback `HTTP_ADDR`
  (`ErrDebugNotLocal`). `DEBUG_ALLOW_REMOTE=true` is the explicit way out. An existing `.env`
  with `HTTP_ADDR=:8080` must be changed; the error says how. The default of `HTTP_ADDR` stays
  `:8080`, which is what a deployment (debug off) wants.
- A POST to the debug API must be same-origin (`http.CrossOriginProtection`: `Sec-Fetch-Site`,
  or `Origin` against `Host`) and carry `X-Debug-Token`, a per-process random token from
  `GET /debug/api/token`. Why both: the origin check relies on headers only browsers send, the
  token on something another site cannot read. The page fetches the token itself and fetches
  it again after a restart.
- Without `DEBUG_ALLOW_REMOTE`, a request whose `Host` is not local is refused on every route.
  Why: DNS rebinding makes another site same-origin, which defeats both checks above and would
  also reach `/query` as `DEBUG_USER`. The review did not list this; it follows from the fix.
- `/query` is unchanged: it only takes `application/json`, so a cross-site form cannot use the
  debug cookie or `DEBUG_USER`.
- Left out: no browser-based cross-origin exploit was run, in the review or here; the tests
  send the headers a browser would. The dev database keeps its fixed credentials, now on
  loopback only. Debug GETs (stats, users) are not behind the token. The token is not tied to
  a browser session: anything that can read `GET /debug/api/token` locally can use it.
  See [security.md](security.md#debug-bypass-development-only).

## 2026-11-11 — Migration lock, image and a production compose file

- Migrations now run under a Postgres advisory lock (goose's session locker). Why: with
  `AUTO_MIGRATE=true`, instances starting together could apply the same migration twice; eight
  concurrent `MigrateUp` calls on an empty database failed about one run in five ("relation
  already exists"). `TestConcurrentMigrateUp` covers it. The wait is polled every second rather
  than goose's default five, so a second instance starts promptly.
- `Dockerfile`: static binary on alpine, non-root. Alpine rather than distroless because the
  compose healthcheck calls `wget` on `/healthz`.
- `deploy/docker-compose.prod.yml` with `deploy/.env.prod.example`: Postgres, a one-shot
  `migrate`, and replicas of the server with debug off and the `AUTH_*` settings required.
  `make docker-build`, `make prod-config`.
- An external database is named with `MEDIABRAIN_DATABASE_URL`, not `DATABASE_URL`: compose
  reads the shell's environment, and a developer's shell usually has `DATABASE_URL` set to the
  dev database.
- No host port and no load balancer: `/query` only accepts the auth proxy, which is specific to
  each deployment. It joins the compose network and uses Docker's DNS for the replicas.
- Left out: a setting for the pool size (`pool_max_conns` in the URL does it), and electing one
  instance to run the grant sweeper (running it everywhere is harmless).
  See [architecture.md](architecture.md#running-several-instances).

## 2026-11-11 — The import is named after Vidispine, not Cantemo

- Everything that was called Cantemo is now called Vidispine: settings `VIDISPINE_URL`,
  `VIDISPINE_USERNAME`, `VIDISPINE_PASSWORD`; mutations `importFromVidispine` and
  `refreshFromVidispine`; `mediabrain vidispine import|refresh` and `make vidispine-import` /
  `vidispine-refresh`; the metadata key `metadata.vidispine`; the version label "Vidispine
  original"; the `vidispine` scenario and the debug UI card and routes; the package
  `internal/vidispineimport`; [vidispine.md](vidispine.md).
- Why: things are named after the API they talk to. The media lives in Cantemo Portal, but only
  the Vidispine API that Portal exposes under `/API` is called; Portal's own API is not.
- The service package is `vidispineimport` because `pkg/vidispine` is the client and two packages
  with one name would need aliases wherever both are used.
- Not migrated: assets imported before this keep `metadata.cantemo` and are not found by
  refresh through it. Nothing real had been imported; re-seed dev data. The entries below keep
  the names of their time.

## 2026-11-11 — Decided: scrubbing previews are sprite sheets

Nothing is built yet. This records the choice so the implementation does not reopen it.

- **Decision:** the preview a user scrubs through is a set of sprite sheets: frames tiled into a
  few JPEGs, with one coarse sheet covering the whole asset so the first hover works at once and
  finer sheets loaded for the part being scrubbed.
- **Detail adapts to length.** The coarse sheet is always 100 frames spread evenly over the
  asset, never closer together than the source frames, so its interval is `duration / 100`: a
  10 s clip gets a frame every 0.1 s, a clip under 100 frames gets every frame, a one-hour asset
  one every 36 s. Finer sheets hold one frame per second and exist only when that is finer than
  the coarse sheet, so for assets longer than 100 s. Each level stores its interval, and the UI
  finds a tile from the timestamp and that interval, so the numbers can change without changing
  the UI. Why: a fixed interval of one second would give a clip under 10 s fewer than 10 frames.
- **Why sprites:** once a sheet is loaded, dragging needs no requests, so it stays instant on a slow
  connection; an asset has a handful of objects instead of one per frame; and plain cached images
  are cheap in a grid of many assets. Several people tried the demo, and sprites gave the best
  experience.
- **Compared in a throwaway demo** on a 14 min 48 s 1080p film, stills 240x102 at one per
  second, with 200 ms added to every request:

  | Option | Size | Objects | Why not |
  |---|---|---|---|
  | Sprite sheets (9 + 1 coarse) | 3.3 MB | 10 | chosen |
  | Single images | 3.2 MB | 888 | one request per frame shown |
  | SQLite file per asset | 3.9 MB | 1 | the browser cannot read it, so one request per frame again |
  | Video, keyframe every 1 s, 12 fps | 9.8 MB | 1 | every pointer move is a range request and a decode |
  | Video, keyframe every 10 s, 12 fps | 6.9 MB | 1 | as above, and a seek decodes up to 10 s |
  | Video of keyframes only, 1 fps | 4.4 MB | 1 | larger than the same frames as sprites, no motion |

  Generating took 12 to 14 s for every option; decoding the source dominates.
- **Left open:** tile size, who runs ffmpeg and when, where the sheets are stored,
  and the authenticated route that serves them. MediaBrain reads no media today, so all of these
  are new. A preview video for hover-to-play is not ruled out as an addition.

## 2026-11-11 — Cantemo in the debug UI

- `/debug/` has a Cantemo card to import one item and to refresh an imported asset, and shows
  the resulting asset and its metadata. Why: trying a real item should not need a GraphQL
  mutation or the CLI.
- It calls new debug API routes (`/debug/api/cantemo…`) that run `cantemo.Service` as the system
  principal, like scenarios do; `devdata.Store.Cantemo` is the source, set in `app.New`.
- Left out: looking at an item without importing it, and a list of imported assets.

## 2026-11-11 — Import and refresh from Cantemo

**What**
- `importFromCantemo` / `mediabrain cantemo import`: one Cantemo (Vidispine) item becomes an
  asset with its metadata and the file of its original shape. `refreshFromCantemo` /
  `cantemo refresh` replaces `metadata.cantemo`. Administrators only. Details in
  [vidispine.md](vidispine.md).
- `pkg/vidispine`: the Vidispine client, extracted from `bccm-flows` as a package other Go
  projects can import, with a fake server for tests.
- `sha1` hashes, the `UNAVAILABLE` error code, settings `CANTEMO_URL`, `CANTEMO_USERNAME`,
  `CANTEMO_PASSWORD`, dev-data scenario `cantemo`, and [codebase.md](codebase.md): a map of the
  code's conventions, so changes need not start with exploring.

**Why these choices**
- *One at a time, by an administrator.* The mapping can be judged on real items before anything
  is imported in bulk, and only administrators may register files.
- *Refresh touches only `metadata.cantemo`.* Title and description may have been edited here;
  Cantemo's values stay available next to them without overwriting anything.
- *The client lives in this repository under `pkg/`.* No new repository to maintain yet; the
  package imports nothing from `internal/`, so it can move without changing.
- *Read side of the client only.* That is what is used and tested here. Flows' write operations
  move over when flows switches to the package.

**Left out on purpose**
Bulk import, scheduled refresh, proxies and other shapes, subtitle sidecars, refreshing files,
mapping Portal's own fields (description, people, tags). Not yet tried against the real Cantemo.

## 2026-11-10 — Yaak workspace and a default debug user

- `yaak/` holds a Yaak workspace with requests for the standard operations.
- `DEBUG_USER` (debug mode only): requests that name no user act as this email, created as an
  administrator when missing. Why: with `make dev` there is no proxy, and the API refused
  everything until a scenario had created a user and one was picked in the debug UI; a data
  reset brought that state back. Without `DEBUG` the setting does nothing.

## 2026-11-10 — First real slice: assets, files, subtitles, projects, security

**What**

- Replaced the `dummy` placeholder with real code on top of the existing data model: programs
  and projects, storage locations, files (hashes, copies), assets (versions, renditions,
  rendition files, project links) and subtitles (import, edit, export).
- GraphQL API for all of it, with dataloaders for every nested field.
- Sign-in behind an auth proxy, the full grant model, system administrators.
- Dev data: `catalog`, `access`, `subtitle-revisions`, `edge-cases` scenarios; the debug UI can
  create users and act as them.
- Migrations: `00006` drops `dummy`, `00007` adds `app_user.is_admin`.

**Why these choices**

- *Files are registered, not scanned.* Reading disks, hashing and probing belong in an ingest
  tool; MediaBrain needed the model and API first. Identity by hash makes registration safe to
  repeat.
- *Subtitle edits create revisions* because the schema is built for it and it gives history and
  safe concurrent editing with one rule (only the latest revision can be edited).
- *Auth by proxy JWT.* Sign-in is handled centrally; MediaBrain still verifies the token so a
  forged header is useless, and only accepts it from trusted proxy addresses.
- *go-jose instead of go-oidc* for verification: no discovery call at startup, and it was the
  library available offline. The JWKS URL is configured explicitly.
- *Administrators are a flag on the user* rather than an SSO group, so admin rights are decided
  in MediaBrain. The first one is set from the CLI.
- *Permissions in the services, not the resolvers*, so the CLI, scenarios and any future
  transport get the same rules.
- *Dataloaders are mandatory* for nested fields; a test counts statements to keep it that way.
- *No in-memory database fake.* Permission rules are SQL; tests run against real Postgres. A
  probing wrapper around the connection gives statement counts and fault injection instead.
- *sqlc emits pointers and `json.RawMessage`* so models bind straight to GraphQL without
  per-field resolvers.

**Left out on purpose**

Disk scanning and probing, subtitle search, tags/credits/rights/groups/notes/collections,
timelines, service tokens, local group management in the API, cursor paging.
