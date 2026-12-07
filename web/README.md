# web

The MediaBrain web UI: [Nuxt](https://nuxt.com) without server rendering,
[Tailwind CSS](https://tailwindcss.com) and [Ark UI](https://ark-ui.com). It talks only to the
API's GraphQL endpoint, `/query`, on its own origin.

Someone who signed in but has been given nothing sees a page saying so (and to ask an
administrator) instead of the app; so does an account sign-in refuses.

Pages so far: **Assets** (`/assets`, the start page): the assets the caller may see, newest
first, 50 at a time with "Load more". For anyone. Administrators also get an "Import from
Vidispine" panel: a `VX-…` id is imported, or re-imported when it was imported before.

**Asset** (`/assets/{id}`, from the list): the preview, with up to three subtitle revisions on it
at once, from any track and revision, in different colours; words that differ from the first
can be highlighted, to compare speech recognition models. Each layer keeps its box, so lines do
not move when one changes. Beside it the asset's details, projects,
versions and metadata. For anyone who may view the asset. The preview plays from
`/media/renditions/{id}`, which the dev server forwards to the API like `/query`. Opening an
asset without scrub sheets asks for them (`requestScrubSheets`); flows makes them in the
background, and the details say where they are. Under the video, a scrub strip shows frames from
the coarse sheet; hovering shows the frame for that time (the coarse tile at once, the
one-a-second tile as soon as its sheet has loaded) and clicking, dragging or the arrow keys seek.
While the sheets are made the strip shimmers and the page checks every 15 s; without them it
says so. In every state it still seeks. In the asset list, each row has a thumbnail from the
coarse sheet; moving the pointer across it shows the asset from start to end. The list has
numbered pages with the total, 25, 50 or 100 per page, kept in the URL.

**Users** (`/users`): people (not service accounts), searched by name or email, with their groups;
make an administrator or not, switch off and on. Not your own account. Each user's grants open under
their row: their own (revoke) and their groups' (shown with the group), and a form to grant a
program, a project of a program, or an asset found by its `AS-` or `VX-` id, at a level, optionally
until a date. Administrators only.

**Storage** (`/storage`): storage locations: create, edit (sent with the revision it was edited
from, so a change made meanwhile is a conflict), delete (refused while copies are registered on
it). Administrators only, as the API decides.

**Service accounts** (`/service-accounts`): list, create, switch off and on, make
an administrator or not.
Administrators only, as the API decides.

**Subtitles** (`/subtitles`): open an asset by its id or a legacy id (`VX-123`), browse its
subtitle tracks and their revisions, and compare two revisions of a track. Read-only, for anyone
who may view the asset.

## Development

```sh
make dev          # the API on 127.0.0.1:8080, in another terminal
make web-install  # once
make web-dev      # http://localhost:3000/admin/
```

The dev server forwards `/query` to the API (`MEDIABRAIN_API` overrides its address). With
`DEBUG_USER` set, as in `.env.example`, the page acts as that administrator.

## Checks

`make web-check` runs the type check, the unit tests (Vitest, coverage of at least 90%) and the
build. The build is static files in `.output/public`.

## Serving

`make build` (and the image) copies the build into `internal/webui/dist` and compiles it into the
binary, which serves it at `/admin/`. A plain `go build` or `make dev` has no `/admin/`; use the
dev server above.

Conventions are in [`docs/codebase.md`](../docs/codebase.md#web-ui).
