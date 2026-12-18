package marketplace

import (
	"bytes"
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInvalidProxyIsRedacted(t *testing.T) {
	for _, raw := range []string{"http://user:secret%xx@gateway:823", "http://user:secret@gateway:99999", "http://gateway:823", "http://user:secret@gateway:823/unexpected", "socks://user:secret@gateway:823"} {
		if _, err := ParseProxyURL(raw); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("expected a redacted configuration error")
		}
	}
}

func TestFacebookProxyAuthFailure(t *testing.T) {
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "CONNECT" || r.Host != "www.facebook.com:443" || r.Header.Get("Proxy-Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("user:private@secret")) {
			t.Error("unexpected CONNECT target or proxy credentials")
		}
		w.WriteHeader(http.StatusProxyAuthRequired)
	}))
	defer proxy.Close()
	addr, _ := url.Parse(proxy.URL)
	config := DefaultFacebookConfig()
	var err error
	config.ProxyURL, err = ParseProxyURL("http://user:private%40secret@" + addr.Host)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	f := NewFacebook(config, slog.New(slog.NewJSONHandler(&logs, nil)))
	_, err = f.Core(context.Background(), "123")
	if ErrorCode(err) != "proxy_auth_failed" || calls.Load() != 1 || f.proxyBytes.Load() == 0 {
		t.Fatalf("unexpected result %v, requests %d, bytes %d", ErrorCode(err), calls.Load(), f.proxyBytes.Load())
	}
	if strings.Contains(logs.String()+err.Error(), "private") {
		t.Fatal("credential leak")
	}
}
