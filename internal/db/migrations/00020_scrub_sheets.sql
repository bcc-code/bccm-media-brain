-- +goose Up
-- One JPEG of frames in a grid, for scrubbing through a version. Flows makes the sheets; the
-- layout is read from the JPEG's comment when they are registered. A sheet never changes: new
-- sheets replace the whole set of a version.
CREATE TABLE scrub_sheet (
    id          text        PRIMARY KEY DEFAULT new_id('SC') CHECK (is_id(id, 'SC')),
    version_id  text        NOT NULL REFERENCES asset_version (id) ON DELETE CASCADE,
    file_id     text        NOT NULL REFERENCES file (id) ON DELETE RESTRICT,
    start_ms    bigint      NOT NULL CHECK (start_ms >= 0),
    interval_ms int         NOT NULL CHECK (interval_ms > 0),
    frames      int         NOT NULL CHECK (frames > 0),
    columns     int         NOT NULL CHECK (columns > 0),
    rows        int         NOT NULL CHECK (rows > 0),
    tile_width  int         NOT NULL CHECK (tile_width > 0),
    tile_height int         NOT NULL CHECK (tile_height > 0),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (frames <= columns * rows),
    UNIQUE (version_id, interval_ms, start_ms)
);
CREATE INDEX scrub_sheet_file_id_idx ON scrub_sheet (file_id);

-- +goose Down
DROP TABLE scrub_sheet;
