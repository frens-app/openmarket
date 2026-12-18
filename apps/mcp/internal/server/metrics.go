package server

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type eventsKey struct{}

type toolEvent struct {
	name  string
	props map[string]any
}

// The stateless SDK drains tool handlers before returning from ServeHTTP.
// Older protocol versions can run several calls in one HTTP request.
type toolEvents struct {
	mu      sync.Mutex
	pending []toolEvent
}

// Only send allowlisted aggregate properties. Failed calls have no result counts.
func record(ctx context.Context, req *mcp.CallToolRequest, event, marketplaceName, outcome string, start time.Time, props map[string]any) {
	props["surface"], props["tool"], props["marketplace"] = "mcp", req.Params.Name, marketplaceName
	props["outcome"], props["duration_ms"] = outcome, time.Since(start).Milliseconds()
	events := ctx.Value(eventsKey{}).(*toolEvents)
	events.mu.Lock()
	events.pending = append(events.pending, toolEvent{event, props})
	events.mu.Unlock()
}

func (events *toolEvents) finish(w http.ResponseWriter, r *http.Request, start time.Time, logger *slog.Logger, capture Capture) {
	if len(events.pending) == 0 {
		return
	}
	// Flush any buffered JSON before stopping the clock. This measures the
	// server boundary, not receipt by the client beyond the reverse proxy.
	status := "flushed"
	if r.Context().Err() != nil {
		status = "canceled"
	} else if err := http.NewResponseController(w).Flush(); err != nil {
		status = "flush_error"
	}
	elapsed := float64(time.Since(start).Microseconds()) / 1000
	for _, event := range events.pending {
		props := event.props
		props["is_smoke"] = r.Header.Get("X-OpenMarket-Smoke") == "1"
		props["response_status"] = status
		props["response_ms"] = elapsed
		attrs := []slog.Attr{slog.String("event", event.name)}
		for k, v := range props {
			attrs = append(attrs, slog.Any(k, v))
		}
		logger.LogAttrs(context.Background(), slog.LevelInfo, "mcp_tool", attrs...)
		if capture != nil {
			capture(event.name, props)
		}
	}
}
