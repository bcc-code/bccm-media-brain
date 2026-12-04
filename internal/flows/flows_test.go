package flows_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/bcc-media/mediabrain/internal/flows"
	"github.com/bcc-media/mediabrain/internal/flows/flowstest"
)

func TestStartScrubSheets(t *testing.T) {
	srv := flowstest.New()
	defer srv.Close()
	c, err := flows.New(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.StartScrubSheets(context.Background(), "AS-1"); err != nil {
		t.Fatal(err)
	}
	got := srv.Started()
	if len(got) != 1 || got[0] != (flowstest.Start{Job: "ScrubSheetsMediaBrain", AssetID: "AS-1", TriggeredBy: "mediabrain"}) {
		t.Fatalf("started = %+v", got)
	}
	srv.Fail(http.StatusInternalServerError)
	if err := c.StartScrubSheets(context.Background(), "AS-1"); err == nil || !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), "unreachable") {
		t.Fatalf("failure = %v", err)
	}
	srv.Close()
	if err := c.StartScrubSheets(context.Background(), "AS-1"); err == nil {
		t.Fatal("a closed server started a workflow")
	}
}

func TestNewRefusesWhatIsNotHTTP(t *testing.T) {
	for _, u := range []string{"", "httpin:8083", "ftp://x", "http://", "::"} {
		if _, err := flows.New(u); err == nil {
			t.Errorf("New(%q) accepted", u)
		}
	}
}
