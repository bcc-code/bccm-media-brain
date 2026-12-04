//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bcc-media/mediabrain/internal/access"
	"github.com/bcc-media/mediabrain/internal/app"
	"github.com/bcc-media/mediabrain/internal/db"
	"github.com/bcc-media/mediabrain/internal/db/sqlc"
	"github.com/bcc-media/mediabrain/internal/fake"
	"github.com/bcc-media/mediabrain/internal/media"
	"github.com/bcc-media/mediabrain/internal/scrub"
)

const setScrubSheets = `mutation($v: ID!, $s: [ScrubSheetInput!]!) { setScrubSheets(versionId: $v, sheets: $s) {
	id assetId versionId url startMs intervalMs frames columns rows tileWidth tileHeight } }`

type scrubSheet struct {
	ID, AssetID, VersionID, URL                              string
	StartMs                                                  int64
	IntervalMs, Frames, Columns, Rows, TileWidth, TileHeight int32
}

// scrubStorage is a storage location on a directory of its own, where a test writes sheets as
// flows would.
type scrubStorage struct {
	id, dir string
}

func newScrubStorage(t *testing.T, admin user) scrubStorage {
	t.Helper()
	dir := t.TempDir()
	var out struct{ CreateStorageLocation struct{ ID string } }
	admin.must(t, `mutation($in: StorageLocationInput!) { createStorageLocation(input: $in) { id } }`,
		map[string]any{"in": map[string]any{"name": "scrub-" + unique(), "kind": "LOCAL", "online": true,
			"baseUri": (&url.URL{Scheme: "file", Path: filepath.ToSlash(dir) + "/"}).String()}}, &out)
	return scrubStorage{out.CreateStorageLocation.ID, dir}
}

// write draws a sheet for each layout and returns the inputs that register them.
func (s scrubStorage) write(t *testing.T, prefix string, layouts ...scrub.Layout) []map[string]any {
	t.Helper()
	var in []map[string]any
	for i, l := range layouts {
		jpeg, err := fake.ScrubSheet(l)
		if err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("%s-%d.jpg", prefix, i)
		s.put(t, name, jpeg)
		in = append(in, map[string]any{"locationId": s.id, "path": name})
	}
	return in
}

func (s scrubStorage) put(t *testing.T, name string, content []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.dir, name), content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func setSheets(t *testing.T, admin user, versionID string, in []map[string]any) []scrubSheet {
	t.Helper()
	var out struct{ SetScrubSheets []scrubSheet }
	admin.must(t, setScrubSheets, map[string]any{"v": versionID, "s": in}, &out)
	return out.SetScrubSheets
}

func TestScrubSheets(t *testing.T) {
	w := newWorld(t, 141)
	store := newScrubStorage(t, w.admin)
	// 250 s: a coarse sheet of one frame every 2.5 s, and 100 + 100 + 50 frames at one a second.
	plan := scrub.Plan(250_000, 40, 24, 14)
	if len(plan) != 4 {
		t.Fatalf("plan = %+v", plan)
	}
	// Given in any order, they come back coarse first, then by time.
	in := store.write(t, "v1", plan...)
	in[1], in[3] = in[3], in[1]
	got := setSheets(t, w.admin, w.c1.version, in)
	if len(got) != 4 || got[0].IntervalMs != 2500 || got[1].StartMs != 0 || got[3].StartMs != 200_000 || got[3].Frames != 50 {
		t.Fatalf("sheets = %+v", got)
	}
	c := got[0]
	if c.AssetID != w.c1.asset || c.VersionID != w.c1.version || c.URL != "/media/scrub/"+c.ID || c.Columns != 10 || c.Rows != 10 ||
		c.TileWidth != 24 || c.TileHeight != 14 || c.Frames != 100 {
		t.Fatalf("coarse = %+v", c)
	}

	// The asset gives the sheets of its latest version that has any, and the tile for a time.
	const read = `query($id: ID!, $t: Int64!) { asset(id: $id) { scrubSheets { id }
		scrubFrame(atMs: $t) { index x y timeMs sheet { id intervalMs } }
		versions { nodes { id scrubSheets { id } } } } }`
	type frame struct {
		Index, X, Y int32
		TimeMs      int64
		Sheet       struct {
			ID         string
			IntervalMs int32
		}
	}
	var out struct {
		Asset *struct {
			ScrubSheets []struct{ ID string }
			ScrubFrame  *frame
			Versions    nodes[struct {
				ID          string
				ScrubSheets []struct{ ID string }
			}]
		}
	}
	w.admin.must(t, read, map[string]any{"id": w.c1.asset, "t": 112_345}, &out)
	f := out.Asset.ScrubFrame
	if len(out.Asset.ScrubSheets) != 4 || f == nil || f.Sheet.ID != got[2].ID || f.Index != 12 || f.X != 48 || f.Y != 14 || f.TimeMs != 112_000 {
		t.Fatalf("asset = %+v frame %+v", out.Asset, f)
	}
	w.admin.must(t, read, map[string]any{"id": w.c1.asset, "t": 250_000}, &out)
	if out.Asset.ScrubFrame != nil {
		t.Fatalf("past the end = %+v", out.Asset.ScrubFrame)
	}

	// The JPEG is served as written, for anyone who may view the asset, and kept by the browser.
	want, err := os.ReadFile(filepath.Join(store.dir, "v1-0.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	res := getMedia(t, w.admin.token, c.URL, "")
	if res.status != http.StatusOK || res.body != string(want) || res.header.Get("Content-Type") != "image/jpeg" ||
		res.header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Fatalf("GET sheet = %d %v", res.status, res.header)
	}
	viewer, stranger := signIn(t), signIn(t)
	grant(t, w.admin, "PROJECT", w.projectA, "VIEW", to(viewer))
	if res := getMedia(t, viewer.token, c.URL, ""); res.status != http.StatusOK {
		t.Fatalf("viewer = %d", res.status)
	}
	viewer.must(t, read, map[string]any{"id": w.c1.asset, "t": 0}, &out)
	if len(out.Asset.ScrubSheets) != 4 {
		t.Fatalf("viewer sheets = %+v", out.Asset)
	}
	for name, path := range map[string]string{"stranger": c.URL, "unknown": "/media/scrub/SC-00000000000000000000000000", "not an id": "/media/scrub/x"} {
		if res := getMedia(t, stranger.token, path, ""); res.status != http.StatusNotFound || res.body == string(want) {
			t.Errorf("%s = %d", name, res.status)
		}
	}
	if res := getMedia(t, "", c.URL, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("nobody = %d", res.status)
	}
	stranger.must(t, read, map[string]any{"id": w.c1.asset, "t": 0}, &out)
	if out.Asset != nil {
		t.Fatalf("stranger sees the asset: %+v", out.Asset)
	}

	// A newer version without sheets does not hide the older one's; once it has its own, they win.
	v2 := newVersion(t, w.admin, w.c1.asset)
	w.admin.must(t, read, map[string]any{"id": w.c1.asset, "t": 0}, &out)
	if len(out.Asset.ScrubSheets) != 4 {
		t.Fatalf("after a new version = %+v", out.Asset.ScrubSheets)
	}
	short := scrub.Plan(8_000, 40, 24, 14)
	v2sheets := setSheets(t, w.admin, v2, store.write(t, "v2", short...))
	w.admin.must(t, read, map[string]any{"id": w.c1.asset, "t": 0}, &out)
	if len(out.Asset.ScrubSheets) != 1 || out.Asset.ScrubSheets[0].ID != v2sheets[0].ID || len(out.Asset.Versions) != 2 ||
		len(out.Asset.Versions[0].ScrubSheets) != 4 || len(out.Asset.Versions[1].ScrubSheets) != 1 {
		t.Fatalf("with v2 = %+v", out.Asset)
	}

	// Setting again replaces the set; the old sheets are gone, their files stay registered.
	again := setSheets(t, w.admin, w.c1.version, in[:1])
	if len(again) != 1 || again[0].ID == got[0].ID {
		t.Fatalf("again = %+v", again)
	}
	if res := getMedia(t, w.admin.token, c.URL, ""); res.status != http.StatusNotFound {
		t.Fatalf("replaced sheet = %d", res.status)
	}
	var files int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM file_copy WHERE location_id = $1`, store.id).Scan(&files); err != nil || files != 5 {
		t.Fatalf("files = %d %v", files, err)
	}
	if cleared := setSheets(t, w.admin, v2, []map[string]any{}); len(cleared) != 0 {
		t.Fatalf("cleared = %+v", cleared)
	}

	// A sheet that cannot be read on this server is unavailable, as a preview is.
	if err := os.Remove(filepath.Join(store.dir, "v1-0.jpg")); err != nil {
		t.Fatal(err)
	}
	if res := getMedia(t, w.admin.token, again[0].URL, ""); res.status != http.StatusServiceUnavailable {
		t.Fatalf("file gone = %d", res.status)
	}

	// The service refuses a caller without a principal, and serves the system.
	svc := media.NewService(sqlc.New(pool), db.PoolTx(pool))
	if _, err := svc.ScrubSheet(context.Background(), v2sheets[0].ID); err == nil {
		t.Fatal("nobody opened a sheet")
	}
	if _, err := svc.ScrubSheet(access.With(context.Background(), access.System()), "SC-00000000000000000000000000"); err == nil {
		t.Fatal("an unknown sheet opened")
	}
}

func TestScrubSheetsRefused(t *testing.T) {
	w := newWorld(t, 142)
	store := newScrubStorage(t, w.admin)
	coarse := scrub.Plan(250_000, 40, 24, 14)[0]
	fine := scrub.Plan(250_000, 40, 24, 14)[1]
	good := store.write(t, "good", coarse)
	before := setSheets(t, w.admin, w.c1.version, good)

	img, err := fake.ScrubSheet(coarse)
	if err != nil {
		t.Fatal(err)
	}
	store.put(t, "text.jpg", []byte("not a picture"))
	// The same picture without its comment: the comment segment is the first after the start.
	n := int(img[4])<<8 | int(img[5])
	store.put(t, "bare.jpg", append([]byte{0xFF, 0xD8}, img[4+n:]...))

	var offline struct{ CreateStorageLocation struct{ ID string } }
	w.admin.must(t, `mutation($in: StorageLocationInput!) { createStorageLocation(input: $in) { id } }`,
		map[string]any{"in": map[string]any{"name": "off-" + unique(), "kind": "LOCAL", "online": false,
			"baseUri": (&url.URL{Scheme: "file", Path: filepath.ToSlash(store.dir) + "/"}).String()}}, &offline)

	sheet := func(loc, path string) map[string]any { return map[string]any{"locationId": loc, "path": path} }
	many := make([]map[string]any, scrub.MaxSheets+1)
	for i := range many {
		many[i] = good[0]
	}
	for name, c := range map[string]struct {
		version string
		sheets  []map[string]any
		code    string
		field   string
	}{
		"unknown location": {w.c1.version, []map[string]any{sheet("SL-00000000000000000000000000", "good-0.jpg")}, "INVALID_INPUT", "sheets[0].locationId"},
		"outside":          {w.c1.version, []map[string]any{good[0], sheet(store.id, "../x.jpg")}, "INVALID_INPUT", "sheets[1].path"},
		"missing":          {w.c1.version, []map[string]any{sheet(store.id, "nothing.jpg")}, "INVALID_INPUT", "sheets[0].path"},
		"a directory":      {w.c1.version, []map[string]any{sheet(store.id, ".")}, "INVALID_INPUT", "sheets[0].path"},
		"not a JPEG":       {w.c1.version, []map[string]any{sheet(store.id, "text.jpg")}, "INVALID_INPUT", "sheets[0].path"},
		"no comment":       {w.c1.version, []map[string]any{sheet(store.id, "bare.jpg")}, "INVALID_INPUT", "sheets[0].path"},
		"offline":          {w.c1.version, []map[string]any{sheet(offline.CreateStorageLocation.ID, "good-0.jpg")}, "INVALID_INPUT", "sheets[0].path"},
		"overlap":          {w.c1.version, append(store.write(t, "fine", fine), store.write(t, "fine-again", fine)...), "INVALID_INPUT", "sheets[1]"},
		"too many":         {w.c1.version, many, "INVALID_INPUT", "sheets"},
		"unknown version":  {"AV-00000000000000000000000000", good, "NOT_FOUND", ""},
	} {
		t.Run(name, func(t *testing.T) {
			e := w.admin.fails(t, c.code, setScrubSheets, map[string]any{"v": c.version, "s": c.sheets})
			if e.Extensions.Field != c.field || strings.Contains(e.Message, store.dir) {
				t.Fatalf("error = %+v", e)
			}
		})
	}

	// A path already registered for other content is a conflict, and the old sheets stay.
	other := scrub.Plan(8_000, 40, 24, 14)[0]
	img, _ = fake.ScrubSheet(other)
	store.put(t, "good-0.jpg", img)
	w.admin.fails(t, "CONFLICT", setScrubSheets, map[string]any{"v": w.c1.version, "s": good})
	var out struct {
		AssetVersion struct{ ScrubSheets []struct{ ID string } }
	}
	w.admin.must(t, `query($id: ID!) { assetVersion(id: $id) { scrubSheets { id } } }`, map[string]any{"id": w.c1.version}, &out)
	if len(out.AssetVersion.ScrubSheets) != 1 || out.AssetVersion.ScrubSheets[0].ID != before[0].ID {
		t.Fatalf("after the conflict = %+v", out.AssetVersion)
	}
}

const requestScrubSheets = `mutation($id: ID!) { requestScrubSheets(assetId: $id) }`

// newPreviewAsset is an asset whose version has a preview rendition, so sheets can be made.
func newPreviewAsset(t *testing.T, admin user, f *fake.Faker, projectID string) string {
	t.Helper()
	a := newAsset(t, admin, f, projectID)
	admin.must(t, `mutation($v: ID!) { createRendition(versionId: $v, input: {kind: ENCODE, purpose: "preview"}) { id } }`,
		map[string]any{"v": newVersion(t, admin, a)}, nil)
	return a
}

func TestScrubRequests(t *testing.T) {
	w := newWorld(t, 143)
	flowsServer.Started()
	status := func(u user, assetID string) string {
		t.Helper()
		var out struct{ Asset struct{ ScrubStatus string } }
		u.must(t, `query($id: ID!) { asset(id: $id) { scrubStatus } }`, map[string]any{"id": assetID}, &out)
		return out.Asset.ScrubStatus
	}
	request := func(u user, assetID string) string {
		t.Helper()
		var out struct{ RequestScrubSheets string }
		u.must(t, requestScrubSheets, map[string]any{"id": assetID}, &out)
		return out.RequestScrubSheets
	}
	started := func(want ...string) {
		t.Helper()
		got := flowsServer.Started()
		if len(got) != len(want) {
			t.Fatalf("started %+v, want %v", got, want)
		}
		for i, s := range got {
			if s.Job != "ScrubSheetsMediaBrain" || s.AssetID != want[i] || s.TriggeredBy != "mediabrain" {
				t.Fatalf("started %+v, want %v", got, want)
			}
		}
	}
	expire := func(assetID string) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), `UPDATE scrub_request SET requested_at = now() - interval '61 minutes' WHERE asset_id = $1`, assetID); err != nil {
			t.Fatal(err)
		}
	}

	// Without a preview there is nothing to make sheets from, and flows is not asked.
	if s := request(w.admin, w.c1.asset); s != "NO_PREVIEW" || status(w.admin, w.c1.asset) != "NO_PREVIEW" {
		t.Fatalf("no preview = %s", s)
	}
	started()

	// A viewer opening the page asks once; while that runs, asking again does nothing.
	a := newPreviewAsset(t, w.admin, w.f, w.projectA)
	viewer, stranger := signIn(t), signIn(t)
	grant(t, w.admin, "PROJECT", w.projectA, "VIEW", to(viewer))
	if s := status(viewer, a); s != "NONE" {
		t.Fatalf("before = %s", s)
	}
	if s := request(viewer, a); s != "PENDING" || status(viewer, a) != "PENDING" {
		t.Fatalf("request = %s", s)
	}
	started(a)
	if s := request(w.admin, a); s != "PENDING" {
		t.Fatalf("again = %s", s)
	}
	started()
	var by string
	if err := pool.QueryRow(context.Background(), `SELECT requested_by FROM scrub_request WHERE asset_id = $1`, a).Scan(&by); err != nil || by != viewer.id {
		t.Fatalf("requested by %q %v", by, err)
	}
	stranger.fails(t, "NOT_FOUND", requestScrubSheets, map[string]any{"id": a})
	w.admin.fails(t, "NOT_FOUND", requestScrubSheets, map[string]any{"id": "AS-00000000000000000000000000"})

	// After an hour without sheets the run is taken to have failed, and it is asked for again.
	expire(a)
	if s := status(viewer, a); s != "NONE" {
		t.Fatalf("expired = %s", s)
	}
	if s := request(viewer, a); s != "PENDING" {
		t.Fatalf("after expiry = %s", s)
	}
	started(a)

	// Flows refusing leaves nothing in progress, so the next visit asks again.
	expire(a)
	flowsServer.Fail(http.StatusInternalServerError)
	s := request(viewer, a)
	flowsServer.Fail(0)
	if s != "UNAVAILABLE" || status(viewer, a) != "NONE" {
		t.Fatalf("flows down = %s", s)
	}
	if s := request(viewer, a); s != "PENDING" {
		t.Fatalf("flows back = %s", s)
	}
	started(a)

	// Registering sheets ends the request.
	var version string
	if err := pool.QueryRow(context.Background(), `SELECT id FROM asset_version WHERE asset_id = $1`, a).Scan(&version); err != nil {
		t.Fatal(err)
	}
	store := newScrubStorage(t, w.admin)
	setSheets(t, w.admin, version, store.write(t, "req", scrub.Plan(8_000, 40, 24, 14)...))
	if s := request(viewer, a); s != "READY" || status(viewer, a) != "READY" {
		t.Fatalf("with sheets = %s", s)
	}
	started()
	var left int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM scrub_request WHERE asset_id = $1`, a).Scan(&left); err != nil || left != 0 {
		t.Fatalf("requests left = %d %v", left, err)
	}

	// Without FLOWS_URL nothing is started.
	b := newPreviewAsset(t, w.admin, w.f, w.projectA)
	svc := scrub.NewService(sqlc.New(pool), db.PoolTx(pool))
	if s, err := svc.Request(access.With(context.Background(), access.System()), b); err != nil || s != scrub.StatusUnavailable {
		t.Fatalf("no flows = %s %v", s, err)
	}
	if _, err := svc.Request(context.Background(), b); err == nil {
		t.Fatal("nobody requested sheets")
	}
	cfg := appConfig()
	cfg.FlowsURL = "httpin:8083"
	if _, err := app.New(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "FLOWS_URL") {
		t.Fatalf("bad FLOWS_URL: %v", err)
	}
}
