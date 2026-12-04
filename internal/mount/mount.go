// Package mount reads files from storage locations mounted on this server. A location with a
// file:// base address must be mounted at the path that address names. Nothing here writes.
package mount

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bcc-media/mediabrain/internal/db/sqlc"
	"github.com/bcc-media/mediabrain/internal/domain"
)

// File is an open copy. The caller closes it.
type File struct {
	*os.File
	Name     string
	ModTime  time.Time
	MimeType string
	Size     int64
}

// Open opens a regular file.
func Open(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("not a regular file")
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &File{File: f, Name: filepath.Base(path), ModTime: info.ModTime(), Size: info.Size()}, nil
}

// LocalPath is where a copy lies on this server: the path of a file:// base address joined with
// the copy's relative path. Anything that would lead outside the base is refused, whatever the
// registered path says.
func LocalPath(baseURI, rel string) (string, bool) {
	u, err := url.Parse(baseURI)
	if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || u.Path == "" {
		return "", false
	}
	base := filepath.Clean(filepath.FromSlash(u.Path))
	path := filepath.Join(base, filepath.FromSlash(rel))
	if path == base || !strings.HasPrefix(path, base+string(filepath.Separator)) {
		return "", false
	}
	return path, true
}

// Copy opens the first copy of a registered file that can be read here: present, on an online
// location that is mounted. None is UNAVAILABLE. It checks no permission: the caller has.
func Copy(ctx context.Context, q sqlc.Querier, fileID string) (*File, error) {
	f, err := q.GetFile(ctx, fileID)
	if err != nil {
		return nil, domain.FromPG(err)
	}
	copies, err := q.ListFileCopies(ctx, []string{fileID})
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(copies))
	for i, c := range copies {
		ids[i] = c.LocationID
	}
	locations, err := q.GetStorageLocations(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]sqlc.StorageLocation, len(locations))
	for _, l := range locations {
		byID[l.ID] = l
	}
	for _, c := range copies {
		l, ok := byID[c.LocationID]
		if !ok || !l.Online || c.Status == sqlc.CopyStatusMissing {
			continue
		}
		path, ok := LocalPath(l.BaseUri, c.Path)
		if !ok {
			continue
		}
		opened, err := Open(path)
		if err != nil {
			slog.WarnContext(ctx, "mount: copy not readable", "file", fileID, "copy", c.ID, "path", path, "error", err)
			continue
		}
		if f.MimeType != nil {
			opened.MimeType = *f.MimeType
		}
		return opened, nil
	}
	slog.WarnContext(ctx, "mount: no readable copy", "file", fileID, "copies", len(copies))
	return nil, domain.Unavailable("the file is on no storage this server can read")
}
