package scrub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"

	"github.com/bcc-media/mediabrain/internal/access"
	"github.com/bcc-media/mediabrain/internal/db"
	"github.com/bcc-media/mediabrain/internal/db/sqlc"
	"github.com/bcc-media/mediabrain/internal/domain"
	"github.com/bcc-media/mediabrain/internal/file"
	"github.com/bcc-media/mediabrain/internal/mount"
)

const (
	// MaxSheets bounds one call: a ten-hour asset at one frame a second is 360 sheets.
	MaxSheets = 1000
	// maxSheetBytes is far above a 2400 px wide JPEG, and keeps a wrong path from reading a video.
	maxSheetBytes = 32 << 20
)

// Sheet is one scrub sheet, as the API shows it.
type Sheet struct {
	sqlc.ScrubSheet
	AssetID string
}

// URL serves the sheet's JPEG (internal/media).
func (s Sheet) URL() string { return "/media/scrub/" + s.ID }

// Frame is the tile of one sheet that shows a time.
type Frame struct {
	Sheet  Sheet
	Index  int32
	X, Y   int32
	TimeMs int64
}

// FrameAt picks the finest sheet that covers t, and its tile. Sheets come coarse first, so the
// search runs from the end.
func FrameAt(sheets []Sheet, t int64) (Frame, bool) {
	for i := len(sheets) - 1; i >= 0; i-- {
		s := sheets[i]
		if t < s.StartMs {
			continue
		}
		idx := (t - s.StartMs) / int64(s.IntervalMs)
		if idx >= int64(s.Frames) {
			continue
		}
		n := int32(idx)
		return Frame{
			Sheet: s, Index: n,
			X: (n % s.Columns) * s.TileWidth, Y: (n / s.Columns) * s.TileHeight,
			TimeMs: s.StartMs + idx*int64(s.IntervalMs),
		}, true
	}
	return Frame{}, false
}

type Service struct {
	q  sqlc.Querier
	tx db.TxRunner
	// Flows makes missing sheets; nil where FLOWS_URL is not set.
	Flows Starter
}

func NewService(q sqlc.Querier, tx db.TxRunner) *Service { return &Service{q: q, tx: tx} }

// SheetInput is where flows wrote one sheet: a path relative to a mounted storage location.
type SheetInput struct {
	LocationID string
	Path       string
}

type read struct {
	in     SheetInput
	layout Layout
	size   int64
	sha256 string
	width  int32
	height int32
}

// Set replaces the scrub sheets of a version with the given ones, in one transaction.
// Administrators only, like every registration of a file. Each sheet is read here: its layout
// from its JPEG comment, its hash and size from its bytes. An empty list removes the sheets.
// The files of replaced sheets stay registered.
func (s *Service) Set(ctx context.Context, versionID string, in []SheetInput) ([]Sheet, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if len(in) > MaxSheets {
		return nil, domain.InvalidField("sheets", "at most %d sheets", MaxSheets)
	}
	v, err := s.q.GetAssetVersion(ctx, versionID)
	if err != nil {
		return nil, domain.FromPG(err)
	}
	sheets := make([]read, len(in))
	layouts := make([]Layout, len(in))
	for i, sh := range in {
		if sheets[i], err = s.read(ctx, i, sh); err != nil {
			return nil, err
		}
		layouts[i] = sheets[i].layout
	}
	if a, b, ok := overlap(layouts); ok {
		return nil, domain.InvalidField(fmt.Sprintf("sheets[%d]", b), "overlaps sheets[%d]: same intervalMs, overlapping times", a)
	}

	caller := ctx
	ctx, release := access.HoldAudit(ctx)
	out := make([]Sheet, len(sheets))
	err = s.tx.InTx(ctx, func(q sqlc.Querier) error {
		if err := q.DeleteScrubSheets(ctx, versionID); err != nil {
			return err
		}
		if err := q.DeleteScrubRequest(ctx, v.AssetID); err != nil {
			return err
		}
		files := file.NewService(q, db.SameTx(q))
		mime := "image/jpeg"
		for i, sh := range sheets {
			f, err := files.Register(ctx, file.RegisterInput{
				SizeBytes: sh.size, MimeType: &mime, Width: &sh.width, Height: &sh.height,
				Hashes: []file.HashInput{{Algo: sqlc.HashAlgoSha256, Value: sh.sha256}},
				Copies: []file.CopyInput{{LocationID: sh.in.LocationID, Path: sh.in.Path}},
			})
			if err != nil {
				return err
			}
			l := sh.layout
			row, err := q.CreateScrubSheet(ctx, sqlc.CreateScrubSheetParams{
				VersionID: versionID, FileID: f.ID, StartMs: l.StartMs, IntervalMs: l.IntervalMs,
				Frames: l.Frames, Columns: l.Columns, Rows: l.Rows, TileWidth: l.TileWidth, TileHeight: l.TileHeight,
			})
			if err != nil {
				return domain.FromPG(err)
			}
			out[i] = Sheet{ScrubSheet: row, AssetID: v.AssetID}
		}
		return nil
	})
	release(err == nil)
	if err != nil {
		return nil, access.Audited(caller, err, "scrub.set", versionID)
	}
	sortSheets(out)
	return out, access.Audited(caller, nil, "scrub.set", versionID, "sheets", len(out))
}

// read opens one sheet on its mounted location and reads what Set needs. What goes wrong is
// the caller's to fix, so it is INVALID_INPUT on the sheet, without the server's paths.
func (s *Service) read(ctx context.Context, i int, in SheetInput) (read, error) {
	field := func(name string) string { return fmt.Sprintf("sheets[%d].%s", i, name) }
	loc, err := s.q.GetStorageLocation(ctx, in.LocationID)
	if err != nil {
		if err = domain.FromPG(err); errors.Is(err, domain.ErrNotFound) {
			return read{}, domain.InvalidField(field("locationId"), "no such storage location")
		}
		return read{}, err
	}
	path, ok := mount.LocalPath(loc.BaseUri, in.Path)
	if !ok || !loc.Online {
		return read{}, domain.InvalidField(field("path"), "not on an online file:// storage location")
	}
	f, err := mount.Open(path)
	if err != nil {
		slog.WarnContext(ctx, "scrub: sheet not readable", "location", loc.ID, "path", path, "error", err)
		return read{}, domain.InvalidField(field("path"), "the sheet cannot be read on this server")
	}
	defer f.Close()
	if f.Size > maxSheetBytes {
		return read{}, domain.InvalidField(field("path"), "larger than %d bytes", maxSheetBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSheetBytes+1))
	if err != nil {
		slog.WarnContext(ctx, "scrub: sheet not readable", "location", loc.ID, "path", path, "error", err)
		return read{}, domain.InvalidField(field("path"), "the sheet cannot be read on this server")
	}
	l, err := ReadLayout(data)
	if err != nil {
		return read{}, domain.InvalidField(field("path"), "%v", err)
	}
	sum := sha256.Sum256(data)
	return read{
		in: in, layout: l, size: int64(len(data)), sha256: hex.EncodeToString(sum[:]),
		width: l.Columns * l.TileWidth, height: l.Rows * l.TileHeight,
	}, nil
}

// sortSheets puts sheets coarse first, then by time, as the queries return them.
func sortSheets(sheets []Sheet) {
	sort.Slice(sheets, func(i, j int) bool {
		a, b := sheets[i], sheets[j]
		if a.IntervalMs != b.IntervalMs {
			return a.IntervalMs > b.IntervalMs
		}
		return a.StartMs < b.StartMs
	})
}

// OfVersions loads the sheets of versions the caller has already been allowed to see.
func (s *Service) OfVersions(ctx context.Context, versionIDs []string) (map[string][]Sheet, error) {
	rows, err := s.q.ListScrubSheetsOfVersions(ctx, versionIDs)
	out := map[string][]Sheet{}
	for _, r := range rows {
		out[r.ScrubSheet.VersionID] = append(out[r.ScrubSheet.VersionID], Sheet{ScrubSheet: r.ScrubSheet, AssetID: r.AssetID})
	}
	return out, err
}

// OfAssets loads the sheets of each asset's latest version that has any, for assets the caller
// has already been allowed to see.
func (s *Service) OfAssets(ctx context.Context, assetIDs []string) (map[string][]Sheet, error) {
	rows, err := s.q.ListScrubSheetsOfAssets(ctx, assetIDs)
	out := map[string][]Sheet{}
	for _, r := range rows {
		out[r.AssetID] = append(out[r.AssetID], Sheet{ScrubSheet: r.ScrubSheet, AssetID: r.AssetID})
	}
	return out, err
}
