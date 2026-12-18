package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/posthog/posthog-go"
)

func TestAnonymousCapture(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, bad := range [][2]string{{"", "us"}, {"phx_not_ingestion", "us"}, {"phc_fixture", "other"}} {
		capture, closeClient := newAnalytics(bad[0], bad[1], logger)
		closeClient()
		if capture != nil {
			t.Fatal("unexpected analytics configuration")
		}
	}
	type event struct {
		Event      string         `json:"event"`
		DistinctID string         `json:"distinct_id"`
		Properties map[string]any `json:"properties"`
	}
	batches := make(chan []event, 2)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Batch []event `json:"batch"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		batches <- body.Batch
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	client, err := posthog.NewWithConfig("phc_fixture", posthog.Config{Endpoint: ts.URL, DisableGeoIP: posthog.Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	capture := posthogCapture(client, logger)
	for range 2 {
		capture("mcp_search_completed", map[string]any{"surface": "mcp", "filtered_out": 3})
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case batch := <-batches:
		if len(batch) != 2 || batch[0].DistinctID == batch[1].DistinctID {
			t.Fatal("expected independent anonymous events")
		}
		for _, e := range batch {
			if e.Event != "mcp_search_completed" || !strings.HasPrefix(e.DistinctID, "mcp-") || e.Properties["$process_person_profile"] != false || e.Properties["$geoip_disable"] != true || e.Properties["filtered_out"] != float64(3) {
				t.Fatalf("unexpected event %+v", e)
			}
		}
	default:
		t.Fatal("nothing delivered to local receiver")
	}
}
