// Package media serves the media of an asset to the browser: the preview of a rendition and the
// scrub sheets of a version, read from a copy on a mounted storage location (internal/mount).
package media

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/bcc-media/mediabrain/internal/access"
	"github.com/bcc-media/mediabrain/internal/asset"
	"github.com/bcc-media/mediabrain/internal/db"
	"github.com/bcc-media/mediabrain/internal/db/sqlc"
	"github.com/bcc-media/mediabrain/internal/domain"
	"github.com/bcc-media/mediabrain/internal/mount"
)

// PreviewPurpose is the purpose of a rendition that is a preview.
const PreviewPurpose = "preview"

type Service struct {
	q      sqlc.Querier
	assets *asset.Service
}

func NewService(q sqlc.Querier, tx db.TxRunner) *Service {
	return &Service{q: q, assets: asset.NewService(q, tx)}
}

// Preview opens the video file of a preview rendition (an encode rendition with purpose
// "preview"). Anyone who may view the asset may watch it. Any other rendition, or one the caller
// may not see, is NOT_FOUND. A preview none of whose copies can be read here is UNAVAILABLE.
func (s *Service) Preview(ctx context.Context, renditionID string) (*mount.File, error) {
	r, err := s.assets.Rendition(ctx, renditionID)
	if err != nil {
		return nil, err
	}
	if r.Kind != sqlc.RenditionKindEncode || r.Purpose == nil || *r.Purpose != PreviewPurpose {
		return nil, domain.ErrNotFound
	}
	attached, err := s.q.ListRenditionFiles(ctx, []string{renditionID})
	if err != nil {
		return nil, err
	}
	for _, a := range attached {
		if a.Role == sqlc.FileRoleVideo {
			return mount.Copy(ctx, s.q, a.FileID)
		}
	}
	return nil, domain.ErrNotFound
}

// ScrubSheet opens the JPEG of a scrub sheet, for anyone who may view its asset.
func (s *Service) ScrubSheet(ctx context.Context, id string) (*mount.File, error) {
	sheet, err := s.q.GetScrubSheet(ctx, id)
	if err != nil {
		return nil, domain.FromPG(err)
	}
	if err := access.RequireAsset(ctx, s.q, sheet.AssetID, access.View); err != nil {
		return nil, err
	}
	return mount.Copy(ctx, s.q, sheet.ScrubSheet.FileID)
}

// Opener is what Handler needs of the Service.
type Opener interface {
	Preview(ctx context.Context, renditionID string) (*mount.File, error)
	ScrubSheet(ctx context.Context, id string) (*mount.File, error)
}

// Handler serves, behind the sign-in middleware:
//
//	GET /media/renditions/{id}  the rendition's preview, with byte ranges so a video can seek
//	GET /media/scrub/{id}       a scrub sheet
func Handler(o Opener) http.Handler {
	mux := http.NewServeMux()
	// The content is the caller's to see, so no shared cache may keep it.
	mux.Handle("GET /media/renditions/{id}", serveFile(o.Preview, "private, max-age=300"))
	// A sheet never changes: a regenerated one is a new sheet with a new id.
	mux.Handle("GET /media/scrub/{id}", serveFile(o.ScrubSheet, "private, max-age=31536000, immutable"))
	return mux
}

func serveFile(open func(context.Context, string) (*mount.File, error), cache string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, err := open(r.Context(), r.PathValue("id"))
		if err != nil {
			status, msg := statusOf(err)
			if status == http.StatusInternalServerError {
				slog.ErrorContext(r.Context(), "media: read failed", "path", r.URL.Path, "error", err)
			}
			http.Error(w, msg, status)
			return
		}
		defer f.Close()
		if f.MimeType != "" {
			w.Header().Set("Content-Type", f.MimeType)
		}
		w.Header().Set("Cache-Control", cache)
		http.ServeContent(w, r, f.Name, f.ModTime, f.File)
	})
}

// statusOf maps a domain error to an HTTP status. Forbidden is not-found here: the reader can
// view the asset or the rendition looks missing, as in the API.
func statusOf(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrForbidden):
		return http.StatusNotFound, "not found"
	case errors.Is(err, domain.ErrUnauthenticated):
		return http.StatusUnauthorized, "unauthenticated"
	case errors.Is(err, domain.ErrUnavailable):
		return http.StatusServiceUnavailable, "preview unavailable"
	}
	return http.StatusInternalServerError, "internal error"
}
