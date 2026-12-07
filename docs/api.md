# GraphQL API

`POST /query`. The schema in `internal/graph/schema/*.graphqls` is the reference; with
`GRAPHQL_PLAYGROUND=true` it can be explored at `/`. Every request must be authenticated
([security.md](security.md)).

Media is not GraphQL: `GET /media/renditions/{id}` serves a rendition's preview (the video file
of an `encode` rendition with purpose `preview`), for anyone who may view the asset, and answers
`Range` requests so a video element can seek. It is read from a copy on a storage location with a
`file://` address, which must be mounted on the server at that path. 404 for any other rendition
or anything the caller may not see, 401 without sign-in, 503 when no copy can be read.
`GET /media/scrub/{id}` serves a scrub sheet's JPEG the same way, for anyone who may view the
asset, cached by the browser for a year (a sheet never changes).

Scrub sheets: flows writes the JPEGs, each with its layout as a JSON comment
(`{"scrub":1,"startMs":0,"intervalMs":1000,"frames":96,"columns":10,"rows":10,"tileWidth":240,"tileHeight":136}`),
to a storage location Media Brain has mounted, then calls `setScrubSheets(versionId, sheets:
[{locationId, path}])` (administrators). It replaces the version's sheets in one transaction and
refuses with `INVALID_INPUT` on `sheets[i].path` a sheet it cannot read, without a scrub comment,
or whose grid does not match the picture, and on `sheets[i]` one that overlaps another of its
interval. `Asset.scrubSheets` gives the sheets of the latest version that has any (coarse first),
`AssetVersion.scrubSheets` those of one version, and `Asset.scrubFrame(atMs)` the finest tile that
shows a time, for search hits.

`User.grants` lists a user's grants that have not expired, their own and their groups' (`groupId`
set); like `User.groups`, another user's are shown to administrators only. Each `Grant` has the
object it is on, `program`, `project` or `asset`, null when the caller may not see it.

Missing sheets are made on demand: `requestScrubSheets(assetId)` (anyone who may view the asset;
the asset page calls it when it opens one without sheets) starts flows' `ScrubSheetsMediaBrain`
through httpin (`FLOWS_URL`) and answers `PENDING`. A request counts as in progress for an hour, so
asking again starts nothing; after that, sheets that never came are asked for again.
`Asset.scrubStatus` is `READY`, `PENDING`, `NONE` or `NO_PREVIEW`; the mutation can also answer
`UNAVAILABLE` (no `FLOWS_URL`, or flows did not take the request, which is then forgotten).

Conventions:

- **Paged lists are connections.** A list that can grow without bound returns
  `{ nodes pageInfo { hasNextPage endCursor } }` and takes `first` (default 50, at most 500) and
  `after`. For the next page pass the `endCursor` you got as `after`; `hasNextPage` says whether
  there is one, so a list that was cut never looks complete. A cursor belongs to the list that
  gave it, with the same other arguments, and is opaque: do not build or parse one.
  - Root lists: `assets` (newest first), `files` (newest first), `users`, `programs` and
    `projects` (by code).
  - Nested lists, paged within each parent: `Asset.versions` (by number), `Program.projects`
    (by code, default 200) and `SubtitleTrack.cues` (in order, default 500, at most 5000).
  - A page does not move when something is added or removed elsewhere in the list: it is what
    follows the item the cursor names.
  - The other nested lists (renditions of a version, files of a rendition, hashes and copies of
    a file) are short and come whole, as plain lists.
  - `assets` can also be read as numbered pages: `offset` skips that many assets (at most
    100 000, not together with `after`), and `AssetConnection.totalCount` counts every asset that
    matches the filter and that the caller may see. The count is a query of its own, run only when
    `totalCount` is asked for. Unlike a cursor page, an offset page moves when assets are added
    before it.
- One operation may cost at most 1 000 000 (`COMPLEXITY_LIMIT_EXCEEDED` otherwise). A field
  costs 1 and a list 1 plus its selection once per item it may return: its `first`, or for a
  list without one an assumed size (10 renditions, 5 files, 3 copies, ...; the table is in
  `internal/graph/complexity.go`). The cost assumes every list is full, so it is far above what
  comes back: one asset with everything down to its cues costs about 544 000, a page of 100
  assets with versions, renditions and files about 860 000. When a query is refused, give the
  nested lists a smaller `first`: `assets(first: 500) { nodes { versions(first: 5) { ... } } }`.
  `nodes` itself costs nothing; `pageInfo` adds its one or two fields per item.
- A request may run for 30 seconds. Then it is stopped, nothing it did is kept, and the answer
  is `TIMEOUT`.
- Lookups by id return `null` when the object does not exist or is not visible.
- `update...` mutations **replace all editable fields**; an optional field left out is cleared,
  and a status left out becomes the default (`PLANNED` for a project, `DRAFT` for a version). So
  a client sends back everything it read, changed or not.
- Objects with an `update...` mutation have a `revision` that counts the edits of their own
  fields. Pass the revision you read as `expectedRevision`: when someone else changed the object
  since, the update is refused with `CONFLICT` and nothing changes. Without `expectedRevision`
  the last write wins. Subtitle tracks have their own revisions (`editSubtitles`).
- Every error carries `extensions.code`; a conflict also says which kind (`reason`, and
  `currentRevision` for a stale one) and an invalid input which `field`
  ([architecture.md](architecture.md#errors)).
- Scalars: `Time` (RFC 3339), `Date` (`YYYY-MM-DD`), `JSON`, `Int64`.

| Area | Queries | Mutations |
|---|---|---|
| Access | `me`, `users` (filter by kind, search name or email), `userGroups`, `grants`; `User.groups` | `grantAccess`, `revokeAccess`, `setUserAdmin`, `setUserActive` |
| Machine clients ([security.md](security.md#machine-clients)) | `serviceAccounts` | `createServiceAccount`, `setServiceAccountActive` |
| Programs, projects | `program(s)`, `project(s)` | `create/update/deleteProgram`, `create/update/deleteProject` |
| Files | `file`, `fileByHash`, `files`, `storageLocations` | `registerFile`, `addFileCopy`, `setFileCopyStatus`, `removeFileCopy`, `deleteFile`, `create/update/deleteStorageLocation` |
| Assets | `asset(s)`, `assetVersion`, `rendition`, `assetTypes`, `languages` | `create/update/deleteAsset`, `linkAssetToProject`, `unlinkAssetFromProject`, `create/update/deleteAssetVersion`, `create/update/deleteRendition`, `attachFile`, `detachFile` |
| Subtitles | `subtitleTrack`, `subtitleTracks` | `importSubtitles`, `editSubtitles`, `deleteSubtitleTrack` |
| Vidispine ([vidispine.md](vidispine.md)) | | `importFromVidispine`, `refreshFromVidispine` |

## Examples

Let another system in (administrators). The name is the system's username at the identity
provider; it then signs in with its own token from there, which must carry the service group:

```graphql
mutation { createServiceAccount(input: {name: "ingest", admin: true}) { id } }
```

Register a file (administrators; typically an ingest tool):

```graphql
mutation {
  registerFile(input: {
    sizeBytes: 1073741824, mimeType: "video/quicktime", codec: "prores", width: 1920, height: 1080,
    hashes: [{algo: XXH3_128, value: "0123456789abcdef0123456789abcdef"}],
    copies: [{locationId: "SL-...", path: "JOSH/S01/A001_0001.mov"}]
  }) { id }
}
```

Create an asset in a project and give it a master file:

```graphql
mutation { createAsset(projectId: "PJ-...", input: {typeId: 1, title: "A001 C003"}) { id } }
mutation { createAssetVersion(assetId: "AS-...", input: {label: "Camera original"}) { id } }
mutation { createRendition(versionId: "AV-...", input: {kind: MASTER, language: "nb"}) { id } }
mutation { attachFile(renditionId: "RE-...", fileId: "FI-...", role: VIDEO) { position } }
```

Import subtitles, edit them, export them:

```graphql
mutation { importSubtitles(input: {versionId: "AV-...", language: "en", format: SRT, content: "1\n00:00:01,000 --> ..."}) { id revision } }
mutation { importSubtitles(input: {versionId: "AV-...", language: "nb", kind: TRANSCRIPT, format: JSON, content: "{\"segments\": [...]}", origin: ASR, source: "nb-whisper-large"}) { id origin source } }
mutation { editSubtitles(trackId: "ST-...", cues: [{startMs: 1000, endMs: 2500, text: "Hello"}]) { id revision parentId } }
query    { subtitleTrack(id: "ST-...") { revision cues { nodes { seq startMs endMs text } pageInfo { hasNextPage endCursor } } export(format: VTT) } }
query    { subtitleTrack(id: "ST-...") { cues { nodes { text words { startMs endMs text confidence } } } export(format: JSON) } }
```

Read an asset with everything under it (a fixed number of database queries, however many assets):

```graphql
query {
  assets(filter: {projectId: "PJ-..."}, first: 20) {
    nodes {
      id title myLevel
      versions(first: 5) { nodes { number status renditions { kind language
        files { role file { sizeBytes codec copies { path location { name } } } }
        subtitleTracks { language revision } } } }
    }
    pageInfo { hasNextPage endCursor }
  }
}
```

Share an asset:

```graphql
mutation { grantAccess(input: {scope: ASSET, scopeId: "AS-...", userEmail: "ada@example.com", level: VIEW}) { id } }
```
