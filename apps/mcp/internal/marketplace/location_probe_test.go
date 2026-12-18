package marketplace

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// Measure only response bodies on the existing signed-out operations. Explicit
// gzip lets us observe compressed bytes before Go transparently expands them.
type locationProbe struct {
	base       http.RoundTripper
	t          *testing.T
	body       []byte
	wire       []byte
	compressed bool
	last       *http.Request
}

func (p *locationProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	p.last = req
	req = req.Clone(req.Context())
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := p.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	defer resp.Body.Close()
	wire, err := io.ReadAll(io.LimitReader(resp.Body, 5_000_001))
	if err != nil {
		return nil, err
	}
	p.wire = wire
	p.body = wire
	p.compressed = resp.Header.Get("Content-Encoding") == "gzip"
	if p.compressed {
		z, err := gzip.NewReader(bytes.NewReader(wire))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		p.body, err = io.ReadAll(io.LimitReader(z, 5_000_001))
		if err != nil {
			return nil, err
		}
		resp.Header.Del("Content-Encoding")
		resp.Header.Del("Content-Length")
		resp.ContentLength = -1
		resp.Uncompressed = true
	}
	p.t.Logf("body_bytes=%d decoded_bytes=%d gzip=%t", len(wire), len(p.body), resp.Uncompressed)
	resp.Body = io.NopCloser(bytes.NewReader(p.body))
	return resp, nil
}

// TestLocationProbe makes one search and at most two sequential detail calls.
// No retries, listing data, IDs or credentials in output.
func TestLocationProbe(t *testing.T) {
	mode := os.Getenv("MCP_LOCATION_PROBE")
	if mode != "1" && mode != "compare" {
		t.Skip("opt-in live location check")
	}
	startLiveProbe(t)
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	tr := http.DefaultTransport.(*http.Transport).Clone()
	defer tr.CloseIdleConnections()
	var total atomic.Int64
	dial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &meteredConn{c, &total}, nil
	}
	probe := &locationProbe{base: tr, t: t}
	f.client.Transport = probe
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	page, err := f.SearchPage(ctx, SearchInput{Query: "desk", Radius: 5}, Origin{Point: Point{37.7793, -122.419}, Source: "coordinates"})
	if err != nil {
		t.Fatal(err)
	}
	known := 0
	var ids []string
	terms := productTerms("desk")
	for _, l := range page.Listings {
		if l.Location != nil {
			known++
			continue
		}
		if (l.Availability == "available" || l.Availability == "unknown") && !shippingOnly(l.DeliveryTypes) && terms.match(l) {
			ids = append(ids, l.ID)
		}
	}
	t.Logf("feed_count=%d feed_points=%d eligible_missing_points=%d", len(page.Listings), known, len(ids))
	for _, id := range ids[:min(2, len(ids))] {
		time.Sleep(probeGap)
		before := total.Load()
		l, err := f.Core(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		body := bytes.TrimPrefix(bytes.TrimSpace(probe.body), []byte("for (;;);"))
		if l.Location == nil {
			if mode == "compare" {
				t.Skip("no point to compare")
			}
			t.Log("no detail point")
			continue
		}
		// Replay this exact response in memory. Compare the earliest usable
		// prefix against the fully validated result, without another request.
		r := bytes.NewReader(probe.wire)
		var src io.Reader = r
		if probe.compressed {
			z, err := gzip.NewReader(r)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			src = z
		}
		if _, err := io.CopyN(io.Discard, src, int64(bytes.Index(probe.body, body))); err != nil {
			t.Fatal(err)
		}
		d := json.NewDecoder(src)
		ok := readPointPrefix(d, []string{"data", "viewer", "marketplace_product_details_page", "target"}, id, *l.Location)
		t.Logf("first_record_point_matches=%t body_bytes_read=%d total_body_bytes=%d decoded_offset=%d total_json_bytes=%d", ok, len(probe.wire)-r.Len(), len(probe.wire), d.InputOffset(), len(body))
		if mode == "compare" {
			if !ok {
				t.Skip("cannot compare prefix")
			}
			t.Logf("full_socket_bytes=%d", total.Load()-before)
			// Compare the same listing using a fresh request body, without
			// populating a cache or serving partial data to a caller.
			time.Sleep(probeGap)
			if err := f.wait(ctx); err != nil {
				t.Fatal(err)
			}
			req := probe.last.Clone(ctx)
			// Keep both sides of this historical gzip comparison on gzip.
			// Let net/http negotiate and transparently decode the second read.
			req.Header.Del("Accept-Encoding")
			req.Body, err = req.GetBody()
			if err != nil {
				t.Fatal(err)
			}
			f.client.Transport = tr
			before = total.Load()
			resp, err := f.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != 200 {
				resp.Body.Close()
				t.Fatalf("status %d", resp.StatusCode)
			}
			reader := bufio.NewReader(io.LimitReader(resp.Body, 5_000_001))
			if prefix, _ := reader.Peek(9); string(prefix) == "for (;;);" {
				reader.Discard(9)
			}
			matched := readPointPrefix(json.NewDecoder(reader), []string{"data", "viewer", "marketplace_product_details_page", "target"}, id, *l.Location)
			resp.Body.Close()
			atClose := total.Load() - before
			time.Sleep(time.Second) // Include in-flight bytes read by the transport.
			t.Logf("http=%s match=%t socket_bytes_at_close=%d socket_bytes_after_1s=%d", resp.Proto, matched, atClose, total.Load()-before)
			return
		}
	}
}

// Follow only the expected target. A related listing can have its own ID
// and location. Stopping here in production would miss trailing errors.
func readPointPrefix(d *json.Decoder, path []string, id string, want Point) bool {
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	var foundID, foundPoint bool
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return false
		}
		if len(path) > 0 && key == path[0] {
			return readPointPrefix(d, path[1:], id, want)
		}
		var raw json.RawMessage
		if d.Decode(&raw) != nil {
			return false
		}
		if len(path) > 0 {
			continue
		}
		switch key {
		case "id":
			var got string
			foundID = json.Unmarshal(raw, &got) == nil && got == id
		case "location":
			var loc object
			if json.Unmarshal(raw, &loc) != nil {
				return false
			}
			lat, lon := number(loc["latitude"]), number(loc["longitude"])
			foundPoint = lat != nil && lon != nil && (Point{*lat, *lon}) == want
		}
		if foundID && foundPoint {
			return true
		}
	}
	return false
}
