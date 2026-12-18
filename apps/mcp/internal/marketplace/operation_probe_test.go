package marketplace

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

// Capture a bounded copy in memory for aggregate measurements. The provider
// still consumes the complete body, including errors and deferred patches.
type operationMeter struct {
	*windowTransport
	wire       bytes.Buffer
	searchVars object
}

type measuredBody struct {
	io.Reader
	io.Closer
}

func (m *operationMeter) RoundTrip(r *http.Request) (*http.Response, error) {
	m.wire.Reset()
	if r.Method == http.MethodPost && m.searchVars == nil {
		body, err := r.GetBody()
		if err != nil {
			return nil, err
		}
		defer body.Close()
		snapshot := r.Clone(r.Context())
		snapshot.Body = body
		if err := json.Unmarshal([]byte(snapshot.FormValue("variables")), &m.searchVars); err != nil {
			return nil, err
		}
	}
	req := r.Clone(r.Context())
	req.Header.Set("Accept-Encoding", "br, gzip")
	resp, err := m.windowTransport.RoundTrip(req)
	if err == nil {
		resp.Body = measuredBody{io.TeeReader(io.LimitReader(resp.Body, 5_000_001), &m.wire), resp.Body}
	}
	return resp, err
}

func (m *operationMeter) report(t *testing.T, label string, f *Facebook, before int64, start time.Time) []byte {
	t.Helper()
	ms := time.Since(start).Milliseconds()
	time.Sleep(time.Second)
	wire := f.proxyBytes.Load() - before
	b, err := readGraphBody(&http.Response{Body: io.NopCloser(bytes.NewReader(m.wire.Bytes())), Header: http.Header{"Content-Encoding": {m.encoding}}})
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(bytes.TrimSpace(b), []byte("for (;;);"))))
	var data, ext, records int
	for {
		var row map[string]json.RawMessage
		err := dec.Decode(&row)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal("invalid response framing")
		}
		records++
		data += len(row["data"])
		ext += len(row["extensions"])
	}
	t.Logf("%s socket=%d body=%d decoded_data=%d decoded_extensions=%d records=%d reused=%t proto=%s encoding=%s ms=%d", label, wire, m.wire.Len(), data, ext, records, m.reused, m.proto, m.encoding, ms)
	return b
}

func comparisonVariables(label, id string) object {
	vars := object{"targetId": id, "scale": 2, "feedbackSource": 56, "feedLocation": "MARKETPLACE_MEGAMALL", "useDefaultActor": false}
	second := label == "secondhand"
	if second {
		vars["referralCode"] = "marketplace_top_picks"
		vars["enableJobEmployerActionBar"] = false
		vars["enableJobSeekerActionBar"] = false
	} else {
		vars["__relay_internal__pv__CometUFISingleLineUFIrelayprovider"] = false
	}
	for k, v := range map[string]bool{
		"CometUFICommentActionLinksRewriteEnabled": false, "CometUFICommentAvatarStickerAnimatedImage": false,
		"CometUFIReactionsEnableShortName": false, "CometUFIShareActionMigration": true,
		"CometUFI_dedicated_comment_routable_dialog_gk": false, "GHLShouldChangeAdIdFieldName": second,
		"GHLShouldChangeSponsoredDataFieldName": second, "IsWorkUser": false, "ShouldUpdateMarketplaceBoostListingBoostedStatus": false,
	} {
		vars["__relay_internal__pv__"+k+"relayprovider"] = v
	}
	return vars
}

// Direct signed-out comparison, one feed, three full details, one alternate
// feed. No proxy, cookies, retries or persisted response data.
func TestOperationProbe(t *testing.T) {
	if os.Getenv("MCP_OPERATION_PROBE") != "direct" {
		t.Skip("opt-in signed-out comparison")
	}
	startLiveProbe(t)
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	tr := meteredDirectTransport(f)
	defer tr.CloseIdleConnections()
	m := &operationMeter{windowTransport: &windowTransport{tr: tr}}
	f.client.Transport = m
	ctx := t.Context()
	center := Point{37.7793, -122.419}
	start := time.Now()
	page, err := f.SearchPage(ctx, SearchInput{Query: "desk", Radius: 5}, Origin{Point: center, Source: "coordinates"})
	if err != nil {
		t.Fatal(err)
	}
	b := m.report(t, "feed", f, 0, start)
	if len(page.Listings) == 0 {
		t.Fatal("empty feed")
	}
	coverageOf(t, b, false)
	id := page.Listings[0].ID
	time.Sleep(probeGap)
	before, start := f.proxyBytes.Load(), time.Now()
	want, err := f.Core(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	m.report(t, "current", f, before, start)
	if want.Location == nil || want.Description == "" {
		t.Fatal("missing reference point or description")
	}
	for _, candidate := range []struct{ label, doc string }{
		{"secondhand", "26090240497332612"}, {"fetchaller", "34344688261796183"},
	} {
		time.Sleep(probeGap)
		before, start = f.proxyBytes.Load(), time.Now()
		root, err := f.graph(ctx, "MarketplacePDPContainerQuery", candidate.doc, comparisonVariables(candidate.label, id))
		if err != nil {
			t.Fatalf("%s: %v", candidate.label, err)
		}
		m.report(t, candidate.label, f, before, start)
		o, _ := get(root, "viewer", "marketplace_product_details_page", "target").(object)
		got, err := parseListing(o)
		if err != nil || got.ID != want.ID {
			t.Fatal("missing or mismatched target")
		}
		t.Logf("same_point=%t same_description=%t same_title=%t same_price=%t same_availability=%t", got.Location != nil && *got.Location == *want.Location, got.Description == want.Description, got.Title == want.Title, got.Price == want.Price, got.Availability == want.Availability)
	}
	time.Sleep(probeGap)
	v := m.searchVars
	v["buyLocation"], v["contextual_data"] = center, nil
	v["savedSearchID"], v["savedSearchQuery"] = nil, "desk"
	v["shouldDeferNonCritical"], v["shouldIncludePopularSearches"] = false, false
	v["topicPageParams"] = object{"location_id": nil, "url": nil}
	v["__relay_internal__pv__GHLShouldChangeMarketplaceSponsoredDataFieldNamerelayprovider"] = true
	before, start = f.proxyBytes.Load(), time.Now()
	_, err = f.graph(ctx, "CometMarketplaceSearchContentPaginationQuery", "27517490627932547", v)
	if err != nil {
		t.Fatalf("alternate feed: %v", err)
	}
	coverageOf(t, m.report(t, "alternate_feed", f, before, start), false)
}
