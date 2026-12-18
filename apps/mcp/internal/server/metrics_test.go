package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"frens.lol/openmarket/mcp/internal/marketplace"
)

type timedWriter struct {
	*httptest.ResponseRecorder
	flushErr error
}

func (w *timedWriter) FlushError() error {
	time.Sleep(10 * time.Millisecond)
	w.Flush()
	return w.flushErr
}

func TestSearchResponseTiming(t *testing.T) {
	const body = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_listings","arguments":{"query":"desk","latitude":1,"longitude":2,"radius":2}}}`
	for _, tc := range []struct {
		status string
		err    error
	}{
		{"flushed", nil},
		{"flush_error", io.ErrClosedPipe},
	} {
		t.Run(tc.status, func(t *testing.T) {
			w := &timedWriter{ResponseRecorder: httptest.NewRecorder(), flushErr: tc.err}
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer fixture")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("MCP-Protocol-Version", "2025-11-25")
			calls := 0
			capture := func(name string, props map[string]any) {
				calls++
				if name != "mcp_search_completed" || !w.Flushed || w.Body.Len() == 0 {
					t.Errorf("expected search analytics after response flush, got %s", name)
				}
				ms, ok := props["response_ms"].(float64)
				tool, hasTool := props["duration_ms"].(int64)
				if !ok || !hasTool || ms < float64(tool)+10 || props["response_status"] != tc.status {
					t.Errorf("expected full response latency including flush, got %+v", props)
				}
			}
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			handler := New(map[string]marketplace.Provider{"facebook": fixtureProvider{}}, "fixture", logger, capture)
			handler.ServeHTTP(w, req)
			if calls != 1 {
				t.Fatalf("got %d events, HTTP %d: %s", calls, w.Code, w.Body)
			}
		})
	}
}
