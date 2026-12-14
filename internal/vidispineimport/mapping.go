package vidispineimport

import (
	"encoding/hex"
	"encoding/json"
	"math"
	"net/url"
	"strings"

	"github.com/bcc-media/mediabrain/internal/db/sqlc"
	"github.com/bcc-media/mediabrain/internal/domain"
	"github.com/bcc-media/mediabrain/internal/file"
	"github.com/bcc-media/mediabrain/pkg/vidispine"
)

func titleOf(m *vidispine.MetadataResult, itemID string) string {
	values := m.ItemValues()
	for _, field := range []string{vidispine.FieldTitle, vidispine.FieldOriginalFilename} {
		for _, v := range values[field] {
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		}
	}
	return itemID
}

// shapeFile is the file of one shape of an item, as MediaBrain records it.
type shapeFile struct {
	shapeID, fileID string
	storageID, path string
	sha1            string
	size            int64
	mimeType, codec *string
	durationMs      *int64
	width, height   *int32
	role            sqlc.FileRole
}

// originalOf returns nil for an item without an original file, such as a placeholder.
func originalOf(shapes *vidispine.ShapeResult) (*shapeFile, error) {
	return fileOf(shapes.GetShape(vidispine.ShapeTagOriginal), "original")
}

// sha1Of returns the file's SHA-1 in lower case, and false when Vidispine has none.
func sha1Of(f *vidispine.File) (string, bool) {
	hash := strings.ToLower(strings.TrimSpace(f.Hash))
	raw, err := hex.DecodeString(hash)
	return hash, err == nil && len(raw) == 20
}

// onTapeWithoutHash reports whether the shape's file is archived (on tape) and Vidispine
// has no SHA-1 for it. MediaBrain cannot identify such a file and records no file without
// a hash, so the import leaves it out instead of refusing the item.
func onTapeWithoutHash(shape *vidispine.Shape) bool {
	if shape == nil || shape.File() == nil {
		return false
	}
	f := shape.File()
	_, ok := sha1Of(f)
	return f.State == vidispine.FileStateArchived && !ok
}

// fileOf returns the file of a shape, nil when there is no shape or it has no file, and an
// error when the file cannot be recorded yet. what names the shape in the error.
func fileOf(shape *vidispine.Shape, what string) (*shapeFile, error) {
	if shape == nil || shape.File() == nil {
		return nil, nil
	}
	f := shape.File()
	switch {
	case f.BeingWritten():
		return nil, domain.Invalid("the %s file is still being written in Vidispine (state %q)", what, f.State)
	case !f.Complete():
		return nil, domain.Invalid("the %s file cannot be used in Vidispine's state %q", what, f.State)
	}
	hash, ok := sha1Of(f)
	if !ok {
		return nil, domain.Invalid("Vidispine has no SHA-1 hash for the %s file yet", what)
	}
	path := strings.TrimLeft(f.Path, "/")
	if f.Storage == "" || path == "" {
		return nil, domain.Invalid("Vidispine does not say where the %s file is stored", what)
	}
	o := &shapeFile{
		shapeID: shape.ID, fileID: f.ID, storageID: f.Storage, path: path, sha1: hash, size: f.Size,
		role: sqlc.FileRoleSidecar,
	}
	if len(shape.MimeType) > 0 && shape.MimeType[0] != "" {
		o.mimeType = &shape.MimeType[0]
	}
	if secs, ok := shape.ContainerComponent.Duration.Seconds(); ok && secs >= 0 {
		ms := int64(math.Round(secs * 1000))
		o.durationMs = &ms
	}
	switch {
	case len(shape.VideoComponent) > 0:
		v := shape.VideoComponent[0]
		o.role, o.codec = sqlc.FileRoleVideo, nonEmpty(v.Codec)
		if v.Resolution.Width > 0 && v.Resolution.Height > 0 {
			w, h := int32(v.Resolution.Width), int32(v.Resolution.Height)
			o.width, o.height = &w, &h
		}
	case len(shape.AudioComponent) > 0:
		o.role, o.codec = sqlc.FileRoleAudio, nonEmpty(shape.AudioComponent[0].Codec)
	}
	return o, nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (o *shapeFile) registerInput(locationID string) file.RegisterInput {
	return file.RegisterInput{
		SizeBytes: o.size, MimeType: o.mimeType, DurationMs: o.durationMs, Codec: o.codec, Width: o.width, Height: o.height,
		Hashes: []file.HashInput{{Algo: sqlc.HashAlgoSha1, Value: o.sha1}},
		Copies: []file.CopyInput{{LocationID: locationID, Path: o.path}},
	}
}

func (o *shapeFile) renditionMetadata() json.RawMessage {
	raw, _ := json.Marshal(map[string]map[string]string{MetadataKey: {"shapeId": o.shapeID, "fileId": o.fileID}})
	return raw
}

// locationOf describes the storage location for a Vidispine storage. It is named after the
// storage id, which is how later imports find it again.
func locationOf(storageID string, storage *vidispine.StorageResult) (file.LocationInput, error) {
	var uris []*url.URL
	for _, m := range storage.Methods {
		u, err := url.Parse(m.URI)
		if err != nil || u.Scheme == "" {
			continue
		}
		// Vidispine keeps access keys and passwords in the URI. They must not end up in a
		// field every administrator can read.
		u.User = nil
		if u.Scheme == "file" {
			uris = append([]*url.URL{u}, uris...)
		} else {
			uris = append(uris, u)
		}
	}
	if len(uris) == 0 {
		return file.LocationInput{}, domain.Invalid("Vidispine storage %s has no address", storageID)
	}
	kind := sqlc.LocationKindNas
	if uris[0].Scheme == "s3" {
		kind = sqlc.LocationKindS3
	}
	return file.LocationInput{Name: storageID, Kind: kind, BaseURI: uris[0].String(), Online: true}, nil
}
