-- +goose Up
-- That flows was asked to make an asset's scrub sheets. For an hour it counts as in progress, so
-- opening the asset again does not ask twice; after that a run that failed is asked for again.
-- Registering sheets removes it.
CREATE TABLE scrub_request (
    asset_id     text        PRIMARY KEY REFERENCES asset (id) ON DELETE CASCADE,
    requested_by text        REFERENCES app_user (id) ON DELETE SET NULL,
    requested_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE scrub_request;
