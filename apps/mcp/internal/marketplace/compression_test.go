package marketplace

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/andybalholm/brotli"
)

func encodeDetail(t *testing.T, encoding string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	var w io.WriteCloser
	switch encoding {
	case "br":
		w = brotli.NewWriterLevel(&buf, 1)
	case "gzip":
		w = gzip.NewWriter(&buf)
	default:
		return data
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDetailEncoding(t *testing.T) {
	for _, enc := range []string{"br", "gzip", "identity"} {
		t.Run(enc, func(t *testing.T) {
			data := []byte(`{"data":{"viewer":{"marketplace_product_details_page":{"target":{"id":"17","marketplace_listing_title":"Desk","location":{"latitude":1,"longitude":2},"redacted_description":{"text":"Oak top"}}}}}}`)
			wire := encodeDetail(t, enc, data)
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept-Encoding") != "br, gzip" {
					t.Error("missing compression negotiation")
				}
				w.Header().Set("Content-Encoding", enc)
				_, _ = w.Write(wire)
			}))
			defer ts.Close()
			f := NewFacebook(DefaultFacebookConfig(), quietLogger())
			f.endpoint = ts.URL
			l, err := f.Core(context.Background(), "17")
			if err != nil || l.Description != "Oak top" || l.DescriptionObservedAt == nil || l.Location == nil || *l.Location != (Point{1, 2}) {
				t.Fatalf("invalid detail: %+v %v", l, err)
			}
		})
	}
}

func TestGraphBodyRejectsInvalidData(t *testing.T) {
	for _, enc := range []string{"br", "gzip", "unsupported"} {
		wire := encodeDetail(t, enc, bytes.Repeat([]byte("a"), 5000001))
		for _, raw := range [][]byte{wire, wire[:1]} {
			r := &http.Response{Header: http.Header{"Content-Encoding": {enc}}, Body: io.NopCloser(bytes.NewReader(raw))}
			if _, err := readGraphBody(r); err == nil {
				t.Fatalf("accepted invalid %s response (%d bytes)", enc, len(raw))
			}
		}
	}
}

func TestFeedEncoding(t *testing.T) {
	data := []byte(`{"data":{"marketplace_search":{"feed_units":{"edges":[{"node":{"listing":{"id":"17","marketplace_listing_title":"Desk"}}}],"page_info":{"has_next_page":false}}}}}`)
	for _, encoding := range []string{"br", "gzip", "identity"} {
		t.Run(encoding, func(t *testing.T) {
			wire := encodeDetail(t, encoding, data)
			p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept-Encoding") != "br, gzip" {
					t.Error("missing feed compression negotiation")
				}
				w.Header().Set("Content-Encoding", encoding)
				_, _ = w.Write(wire)
			})
			for _, diagnostic := range []bool{false, true} {
				if diagnostic {
					p.source.client.Transport = diagnosticTransport{t, http.DefaultTransport}
				}
				page, err := p.source.SearchPage(t.Context(), SearchInput{Query: "desk", Radius: 5}, Origin{})
				if err != nil || len(page.Listings) != 1 || page.Listings[0].ID != "17" {
					t.Fatalf("diagnostic=%t: unexpected feed %+v %v", diagnostic, page, err)
				}
			}
		})
	}
}
