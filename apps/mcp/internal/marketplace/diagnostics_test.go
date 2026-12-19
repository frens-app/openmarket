package marketplace

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCooldownUsesLongestDeadline(t *testing.T) {
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	f.block("upstream_throttled", 300)
	err := f.block("upstream_throttled", 60)
	if seconds := FailureMetrics(err)["retry_after_seconds"].(int); seconds < 299 || seconds > 300 {
		t.Fatalf("shorter rejection hid existing cooldown: %d", seconds)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	err = f.cooldownLocked(f.blockedUntil.Add(-125500 * time.Millisecond))
	if FailureMetrics(err)["retry_after_seconds"] != 126 || f.cooldownLocked(f.blockedUntil) != nil {
		t.Fatal("incorrect remaining cooldown")
	}
}

func TestGraphFailureCode(t *testing.T) {
	for _, tc := range []struct {
		body    string
		want    int
		outcome string
	}{
		{`{"errors":[{"code":1675004,"message":"translated"}]}`, 1675004, "upstream_throttled"},
		{`{"errors":[{"code":15},{"extensions":{"code":"42"},"message":"Too many requests"}]}`, 42, "upstream_throttled"},
		{`{"error":{"code":1675012,"message":"bad input"}}`, 1675012, "upstream_invalid_response"},
		{`{"error":"temporarily blocked"}`, 0, "upstream_throttled"},
		{`{"errors":[{"code":1.5}]}`, 0, "upstream_invalid_response"},
		{`{"errors":[{"code":"123456789012345"}]}`, 0, "upstream_invalid_response"},
		{`{"errors":[{"code":"do not log"}]}`, 0, "upstream_invalid_response"},
	} {
		var code int
		_, err := decodeGraphWithCode([]byte(tc.body), &code)
		if code != tc.want || ErrorCode(err) != tc.outcome {
			t.Errorf("got %d %v, want %d %s", code, err, tc.want, tc.outcome)
		}
	}
}

func TestThrottleDiagnostics(t *testing.T) {
	var requests atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			io.WriteString(w, `{"data":{"marketplace_search":{"feed_units":{"edges":[],"page_info":{"has_next_page":false}}}}}`)
			return
		}
		io.WriteString(w, `{"errors":[{"code":1675004,"message":"rate limit exceeded private-body"}]}`)
	}))
	defer ts.Close()
	var logs bytes.Buffer
	f := NewFacebook(DefaultFacebookConfig(), slog.New(slog.NewJSONHandler(&logs, nil)))
	f.endpoint, f.config.RequestInterval = ts.URL, 0
	p := NewFacebookProvider(f)
	in := SearchInput{Query: "private-query", Latitude: ptr(0), Longitude: ptr(0), Radius: 5}
	if _, err := p.Search(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	in.Radius = 6
	_, err := p.Search(t.Context(), in)
	props := FailureMetrics(err)
	if ErrorCode(err) != "upstream_throttled" || props["upstream_operation"] != "CometMarketplaceSearchContentPaginationQuery" || props["graphql_error_code"] != 1675004 || props["upstream_http_status"] != 200 || props["cooldown_hit"] != false || props["connection_reused"] != true || props["retry_after_seconds"] != 60 {
		t.Fatalf("missing upstream evidence: %v %v", props, err)
	}
	b, _ := json.Marshal(props)
	if strings.Contains(string(b)+logs.String()+err.Error(), "private-") || !strings.Contains(logs.String(), `"graphql_error_code":1675004`) || !strings.Contains(logs.String(), `"connection_reused":false`) {
		t.Fatalf("unexpected server diagnostics: %s", logs.String())
	}
	_, err = p.Search(t.Context(), in)
	props = FailureMetrics(err)
	if ErrorCode(err) != "upstream_throttled" || requests.Load() != 2 || props["cooldown_hit"] != true || props["graphql_error_code"] != nil || props["upstream_http_status"] != nil || props["connection_reused"] != nil {
		t.Fatalf("local cooldown counted as network request: %v %v", props, err)
	}
}

func TestSameSearchDiagnosticsAndGraphRetryAfter(t *testing.T) {
	var calls atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			io.WriteString(w, `{"data":{"marketplace_search":{"feed_units":{"edges":[],"page_info":{"has_next_page":false}}}}}`)
			return
		}
		w.Header().Set("Retry-After", "123")
		io.WriteString(w, `{"errors":[{"code":1675004}]}`)
	})
	var logs bytes.Buffer
	p.source.logger = slog.New(slog.NewJSONHandler(&logs, nil))
	in := SearchInput{Query: "private-search", Radius: 5}
	for i, radius := range []float64{5, 7, 5, 5} {
		in.Radius = radius
		_, err := p.source.SearchPage(t.Context(), in, Origin{Point: Point{37.775, -122.419444}})
		if (i < 2 && err != nil) || (i >= 2 && (ErrorCode(err) != "upstream_throttled" || FailureMetrics(err)["retry_after_seconds"] != 123)) {
			t.Fatalf("step %d: %v", i, err)
		}
		if strings.Contains(logs.String(), "private-search") || strings.Contains(logs.String(), "37.775") {
			t.Fatal("sensitive search input leaked")
		}
		var record object
		if err := json.Unmarshal(logs.Bytes(), &record); err != nil {
			t.Fatal(err)
		}
		logs.Reset()
		if i < 3 && record["same_search_recently_ok"] != (i == 2) {
			t.Fatalf("wrong search comparison at step %d", i)
		}
		if i == 2 && (record["upstream_retry_after_seconds"] != 123.0 || record["prior_success_age_seconds"] == nil) {
			t.Fatal("missing upstream retry or recent success timing")
		}
		if i == 3 && (record["same_search_recently_ok"] != nil || record["upstream_retry_after_seconds"] != nil || calls.Load() != 3) {
			t.Fatal("local cooldown must not look like a network attempt")
		}
	}
}
