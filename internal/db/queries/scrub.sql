-- name: GetScrubSheet :one
SELECT sqlc.embed(s), v.asset_id FROM scrub_sheet s
JOIN asset_version v ON v.id = s.version_id WHERE s.id = $1;

-- name: DeleteScrubSheets :exec
DELETE FROM scrub_sheet WHERE version_id = $1;

-- name: CreateScrubSheet :one
INSERT INTO scrub_sheet (version_id, file_id, start_ms, interval_ms, frames, columns, rows, tile_width, tile_height)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING *;

-- name: ListScrubSheetsOfVersions :many
-- Coarse first: the largest interval, then by time.
SELECT sqlc.embed(s), v.asset_id FROM scrub_sheet s
JOIN asset_version v ON v.id = s.version_id
WHERE s.version_id = ANY(@version_ids::text[])
ORDER BY s.version_id, s.interval_ms DESC, s.start_ms;

-- name: ListScrubSheetsOfAssets :many
-- The sheets of each asset's latest version that has any.
SELECT sqlc.embed(s), v.asset_id FROM scrub_sheet s
JOIN asset_version v ON v.id = s.version_id
WHERE v.id IN (
    SELECT DISTINCT ON (av.asset_id) av.id FROM asset_version av
    WHERE av.asset_id = ANY(@asset_ids::text[])
      AND EXISTS (SELECT 1 FROM scrub_sheet x WHERE x.version_id = av.id)
    ORDER BY av.asset_id, av.number DESC
)
ORDER BY v.asset_id, s.interval_ms DESC, s.start_ms;
