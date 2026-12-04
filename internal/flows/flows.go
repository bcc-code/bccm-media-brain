// Package flows starts workflows in flows (Temporal) through its httpin service.
package flows

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ScrubSheetsJob is httpin's name for the workflow that makes an asset's scrub sheets and
// registers them with setScrubSheets.
const ScrubSheetsJob = "ScrubSheetsMediaBrain"

type Client struct {
	base *url.URL
	http *http.Client
}

// New returns a client for httpin at baseURL (http://host:port).
func New(baseURL string) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("flows: %q is not an http(s) address", baseURL)
	}
	return &Client{base: u, http: &http.Client{Timeout: 10 * time.Second}}, nil
}

// StartScrubSheets starts the scrub sheet workflow for an asset. httpin answers once the
// workflow is started, not when it is done; a request while one runs joins it.
func (c *Client) StartScrubSheets(ctx context.Context, assetID string) error {
	u := c.base.JoinPath("trigger", ScrubSheetsJob)
	u.RawQuery = url.Values{"assetID": {assetID}, "triggeredBy": {"mediabrain"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), nil)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("flows: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("flows: %s answered %d: %s", ScrubSheetsJob, res.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
