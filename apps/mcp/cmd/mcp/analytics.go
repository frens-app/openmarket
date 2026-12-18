package main

import (
	"crypto/rand"
	"log/slog"
	"strings"
	"time"

	"frens.lol/openmarket/mcp/internal/server"
	"github.com/posthog/posthog-go"
)

// Opt-in only. The client uses its own transport, never the Facebook proxy.
func newAnalytics(token, region string, logger *slog.Logger) (server.Capture, func()) {
	disabled := func() {}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, disabled
	}
	if region == "" {
		region = "us"
	}
	if !strings.HasPrefix(token, "phc_") || (region != "us" && region != "eu") {
		logger.Warn("mcp_analytics_invalid_configuration")
		return nil, disabled
	}
	client, err := posthog.NewWithConfig(token, posthog.Config{
		Endpoint:            "https://" + region + ".i.posthog.com",
		DisableGeoIP:        posthog.Ptr(true),
		MaxRetries:          posthog.Ptr(1),
		MaxEnqueuedRequests: 10,
		BatchSubmitTimeout:  -1,
		BatchUploadTimeout:  3 * time.Second,
		ShutdownTimeout:     3 * time.Second,
	})
	if err != nil {
		logger.Warn("mcp_analytics_unavailable")
		return nil, disabled
	}
	return posthogCapture(client, logger), func() {
		if err := client.Close(); err != nil {
			logger.Warn("mcp_analytics_flush_failed")
		}
	}
}

func posthogCapture(client posthog.Client, logger *slog.Logger) server.Capture {
	return func(event string, props map[string]any) {
		// This stateless service counts events. Never infer a person from the
		// API key, IP, user agent, search inputs or an iOS account.
		props["$process_person_profile"] = false
		if err := client.Enqueue(posthog.Capture{Event: event, DistinctId: "mcp-" + rand.Text(), Properties: props}); err != nil {
			logger.Warn("mcp_analytics_enqueue_failed", "event", event)
		}
	}
}
