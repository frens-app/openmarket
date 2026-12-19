package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"frens.lol/openmarket/mcp/internal/marketplace"
	"frens.lol/openmarket/mcp/internal/server"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server_stopped", "error", err.Error())
		os.Exit(1)
	}
}

const premiumProxyEnv = "DATAIMPULSE_PREMIUM_RESIDENTIAL_PROXY_URL"

// Select once at startup. Never switch routes in response to a rejection.
func facebookProxy() (*url.URL, string, error) {
	if raw := os.Getenv(premiumProxyEnv); raw != "" {
		proxy, err := marketplace.ParseProxyURL(raw)
		if err != nil {
			return nil, "", fmt.Errorf("invalid %s (expected http[s]://login:password@host:port)", premiumProxyEnv)
		}
		return proxy, "dataimpulse_premium", nil
	}
	proxy, err := marketplace.ParseProxyURL(os.Getenv("FACEBOOK_PROXY_URL"))
	if err != nil {
		return nil, "", err
	}
	if proxy == nil {
		return nil, "direct", nil
	}
	return proxy, "default_proxy", nil
}

func run(logger *slog.Logger) error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid PORT")
	}
	proxy, route, err := facebookProxy()
	if err != nil {
		return err
	}
	logger = logger.With("facebook_proxy_route", route)
	config := marketplace.DefaultFacebookConfig()
	config.ProxyURL = proxy
	for name, target := range map[string]*string{"FACEBOOK_SEARCH_DOCUMENT_ID": &config.SearchDocumentID, "FACEBOOK_DETAIL_DOCUMENT_ID": &config.DetailDocumentID, "FACEBOOK_MEDIA_DOCUMENT_ID": &config.MediaDocumentID, "FACEBOOK_LOCATION_DOCUMENT_ID": &config.LocationDocumentID} {
		if value := os.Getenv(name); value != "" {
			if _, err := strconv.ParseUint(value, 10, 64); err != nil {
				return fmt.Errorf("invalid %s", name)
			}
			*target = value
		}
	}
	if value := os.Getenv("FACEBOOK_REQUEST_INTERVAL_MS"); value != "" {
		ms, err := strconv.Atoi(value)
		if err != nil || ms < 100 || ms > 10000 {
			return fmt.Errorf("FACEBOOK_REQUEST_INTERVAL_MS must be between 100 and 10000")
		}
		config.RequestInterval = time.Duration(ms) * time.Millisecond
	}
	providers := map[string]marketplace.Provider{"facebook": marketplace.NewFacebookProvider(marketplace.NewFacebook(config, logger))}
	capture, closeAnalytics := newAnalytics(os.Getenv("MCP_POSTHOG_PROJECT_TOKEN"), os.Getenv("MCP_POSTHOG_REGION"), logger)
	defer closeAnalytics()
	httpServer := &http.Server{Addr: net.JoinHostPort("", port), Handler: server.New(providers, logger, capture), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Info("server_started", "port", port, "marketplaces", []string{"facebook"}, "database", false, "analytics_enabled", capture != nil, "facebook_proxy_enabled", config.ProxyURL != nil, "request_interval_ms", config.RequestInterval.Milliseconds())
	stopped := make(chan error, 1)
	go func() { stopped <- httpServer.ListenAndServe() }()
	select {
	case err := <-stopped:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		// Drain active requests before the deferred analytics flush.
		shutdown, cancel := context.WithTimeout(context.Background(), httpServer.WriteTimeout)
		defer cancel()
		return httpServer.Shutdown(shutdown)
	}
}
