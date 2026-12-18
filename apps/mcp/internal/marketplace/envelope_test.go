package marketplace

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Match the scale of a signed-out detail, without storing an actual response.
func syntheticDetail(b *testing.B) []byte {
	b.Helper()
	target := fixtureListing("1", ptr(0.01))
	target["redacted_description"] = object{"text": "Desk"}
	target["padding"] = string(bytes.Repeat([]byte{'a'}, 9300))
	module := object{"name": "web-resource", "paths": []string{"alpha", "beta"}, "metadata": string(bytes.Repeat([]byte{'x'}, 148))}
	modules := make([]object, 2048)
	for i := range modules {
		modules[i] = module
	}
	raw, err := json.Marshal(object{"data": object{"viewer": object{"marketplace_product_details_page": object{"target": target}}}, "extensions": object{"resources": modules, "is_final": true}})
	if err != nil {
		b.Fatal(err)
	}
	return raw
}

func BenchmarkGraphEnvelope(b *testing.B) {
	data := syntheticDetail(b)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		root, err := decodeGraph(data)
		if err != nil || get(root, "viewer", "marketplace_product_details_page", "target", "id") != "1" {
			b.Fatal("invalid detail")
		}
	}
}

func TestGraphEnvelope(t *testing.T) {
	for _, tc := range []struct {
		body, code string
	}{
		{`{"data":{"id":"1"},"extensions":{"js":[1,2]},"errors":[{"message":"rate limit"}]}`, "upstream_throttled"},
		{`{"data":{"id":"1"},"error":"temporarily blocked"}`, "upstream_throttled"},
		{`{"data":{"id":"1"},"extensions":{"js":[1,2]}`, "upstream_invalid_response"},
		{`{"data":{"id":"1"}} trailing`, "upstream_invalid_response"},
		{`{"data":{"id":"1"},"path":["other"]}`, "upstream_invalid_response"},
	} {
		if _, err := decodeGraph([]byte(tc.body)); ErrorCode(err) != tc.code {
			t.Errorf("expected %s, got %v", tc.code, err)
		}
	}
	for _, body := range []string{
		`for (;;);{"extensions":{"data":[1,2]},"data":{"id":"1"},"errors":[]}`,
		`{"data":{"id":"0"}}{"data":{"id":"1"}}`,
	} {
		root, err := decodeGraph([]byte(body))
		if err != nil || root["id"] != "1" {
			t.Fatalf("bad data: %v %v", root, err)
		}
	}
}
