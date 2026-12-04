package scrub

import (
	"context"
	"errors"
	"log/slog"

	"github.com/bcc-media/mediabrain/internal/access"
	"github.com/bcc-media/mediabrain/internal/db/sqlc"
	"github.com/bcc-media/mediabrain/internal/domain"
)

// Status is where an asset's scrub sheets are.
type Status string

const (
	StatusReady Status = "READY"
	// StatusPending: flows was asked less than an hour ago.
	StatusPending Status = "PENDING"
	// StatusNone: none, and none asked for; requesting starts them.
	StatusNone Status = "NONE"
	// StatusNoPreview: nothing to make them from.
	StatusNoPreview Status = "NO_PREVIEW"
	// StatusUnavailable: flows is not configured here, or did not take the request.
	StatusUnavailable Status = "UNAVAILABLE"
)

// Starter starts the workflow that makes an asset's sheets (internal/flows).
type Starter interface {
	StartScrubSheets(ctx context.Context, assetID string) error
}

func statusOf(r sqlc.ScrubStatusesRow) Status {
	switch {
	case r.Ready:
		return StatusReady
	case r.Pending:
		return StatusPending
	case !r.HasPreview:
		return StatusNoPreview
	}
	return StatusNone
}

// Statuses loads the status of assets the caller has already been allowed to see.
func (s *Service) Statuses(ctx context.Context, assetIDs []string) (map[string]Status, error) {
	rows, err := s.q.ScrubStatuses(ctx, assetIDs)
	out := make(map[string]Status, len(rows))
	for _, r := range rows {
		out[r.ID] = statusOf(r)
	}
	return out, err
}

// Request asks flows to make the sheets of an asset that has none, unless it was asked less
// than an hour ago. Anyone who may view the asset may ask: opening its page does. It returns
// the status after asking.
func (s *Service) Request(ctx context.Context, assetID string) (Status, error) {
	if _, err := s.q.GetAsset(ctx, assetID); err != nil {
		return "", domain.FromPG(err)
	}
	if err := access.RequireAsset(ctx, s.q, assetID, access.View); err != nil {
		return "", err
	}
	rows, err := s.q.ScrubStatuses(ctx, []string{assetID})
	if err != nil {
		return "", err
	}
	if len(rows) != 1 {
		return "", domain.ErrNotFound
	}
	if st := statusOf(rows[0]); st != StatusNone {
		return st, nil
	}
	if s.Flows == nil {
		return StatusUnavailable, nil
	}
	p, _ := access.From(ctx)
	var by *string
	if p.UserID != "" {
		by = &p.UserID
	}
	if _, err := s.q.ClaimScrubRequest(ctx, sqlc.ClaimScrubRequestParams{AssetID: assetID, RequestedBy: by}); err != nil {
		if errors.Is(domain.FromPG(err), domain.ErrNotFound) {
			return StatusPending, nil // another request got there first
		}
		return "", err
	}
	if err := s.Flows.StartScrubSheets(ctx, assetID); err != nil {
		slog.WarnContext(ctx, "scrub: flows did not start the sheets", "asset", assetID, "error", err)
		// Without a workflow nothing is in progress, so the next visit asks again.
		if err := s.q.DeleteScrubRequest(ctx, assetID); err != nil {
			return "", err
		}
		return StatusUnavailable, nil
	}
	return StatusPending, access.Audited(ctx, nil, "scrub.request", assetID)
}
