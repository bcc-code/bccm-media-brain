package media

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bcc-media/mediabrain/internal/domain"
	"github.com/bcc-media/mediabrain/internal/mount"
)

type fakeOpener struct {
	path, mime string
	err        error
	id         string
}

func (f *fakeOpener) open(id string) (*mount.File, error) {
	f.id = id
	if f.err != nil {
		return nil, f.err
	}
	o, err := mount.Open(f.path)
	if err != nil {
		return nil, err
	}
	o.MimeType = f.mime
	return o, nil
}

func (f *fakeOpener) Preview(_ context.Context, id string) (*mount.File, error) { return f.open(id) }
func (f *fakeOpener) ScrubSheet(_ context.Context, id string) (*mount.File, error) {
	return f.open(id)
}

func get(o Opener, method, path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	Handler(o).ServeHTTP(rec, req)
	return rec
}

func serve(o Opener, method string, header map[string]string) *httptest.ResponseRecorder {
	return get(o, method, "/media/renditions/RE-1", header)
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHandlerServesRanges(t *testing.T) {
	p := &fakeOpener{path: writeFile(t, "preview.mp4", "0123456789"), mime: "video/mp4"}
	rec := serve(p, http.MethodGet, map[string]string{"Range": "bytes=2-4"})
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "234" || p.id != "RE-1" {
		t.Fatalf("range = %d %q for %q", rec.Code, rec.Body, p.id)
	}
	h := rec.Header()
	if h.Get("Content-Type") != "video/mp4" || h.Get("Content-Range") != "bytes 2-4/10" || h.Get("Cache-Control") != "private, max-age=300" {
		t.Fatalf("headers = %v", h)
	}
	if rec := serve(p, http.MethodGet, nil); rec.Code != http.StatusOK || rec.Body.String() != "0123456789" || rec.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("whole = %d %q %v", rec.Code, rec.Body, rec.Header())
	}
	if rec := serve(p, http.MethodHead, nil); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD = %d %q", rec.Code, rec.Body)
	}
	// Without a registered type, the file's name says it.
	p.mime = ""
	if rec := serve(p, http.MethodGet, nil); rec.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("type from the name = %q", rec.Header().Get("Content-Type"))
	}
}

func TestHandlerErrors(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
	}{
		{domain.ErrNotFound, http.StatusNotFound},
		{domain.ErrForbidden, http.StatusNotFound},
		{domain.ErrUnauthenticated, http.StatusUnauthorized},
		{domain.Unavailable("the preview is on no storage this server can read"), http.StatusServiceUnavailable},
		{fmt.Errorf("db: %w", errors.New("connection refused")), http.StatusInternalServerError},
	} {
		rec := serve(&fakeOpener{err: c.err}, http.MethodGet, nil)
		if rec.Code != c.status {
			t.Errorf("%v = %d, want %d", c.err, rec.Code, c.status)
		}
		// Nothing about the cause reaches the caller.
		if strings.Contains(rec.Body.String(), "connection") || strings.Contains(rec.Body.String(), "storage") {
			t.Errorf("%v leaked: %q", c.err, rec.Body)
		}
	}
}

func TestHandlerServesScrubSheets(t *testing.T) {
	o := &fakeOpener{path: writeFile(t, "coarse.jpg", "jpeg"), mime: "image/jpeg"}
	rec := get(o, http.MethodGet, "/media/scrub/SC-1", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "jpeg" || o.id != "SC-1" {
		t.Fatalf("sheet = %d %q for %q", rec.Code, rec.Body, o.id)
	}
	if h := rec.Header(); h.Get("Content-Type") != "image/jpeg" || h.Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Fatalf("headers = %v", h)
	}
	if rec := get(o, http.MethodGet, "/media/other/SC-1", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown route = %d", rec.Code)
	}
}
