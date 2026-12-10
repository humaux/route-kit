package v2dat

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"testing"

	"github.com/humaux/route-kit/internal/domain/routing"
)

func TestAppendVarint(t *testing.T) {
	got := appendVarint(nil, 300)
	want := []byte{0xac, 0x02}
	if !bytes.Equal(got, want) {
		t.Fatalf("varint 300 = %x, want %x", got, want)
	}
}

func TestEncodeDomainFields(t *testing.T) {
	got := encodeDomain(domainRootDomain, "example.com")
	prefix := []byte{0x08, 0x02, 0x12, 0x0b}
	if !bytes.HasPrefix(got, prefix) {
		t.Fatalf("domain prefix = %x, want %x", got, prefix)
	}
	if !bytes.HasSuffix(got, []byte("example.com")) {
		t.Fatalf("domain value missing: %x", got)
	}
}

func TestEncodeCIDR(t *testing.T) {
	got := encodeCIDR(netip.MustParsePrefix("192.0.2.0/24"))
	want := []byte{0x0a, 0x04, 0xc0, 0x00, 0x02, 0x00, 0x10, 0x18}
	if !bytes.Equal(got, want) {
		t.Fatalf("cidr = %x, want %x", got, want)
	}
}

func TestRoutingOrderMatchesDomainOrder(t *testing.T) {
	rulesBySet := map[string][]routing.Rule{
		"private":      {{Set: "private", Kind: routing.MatchSuffix, Value: "router.local", Action: routing.ActionDirect}},
		"webrtc-guard": {{Set: "webrtc-guard", Kind: routing.MatchPort, Port: 3478, Action: routing.ActionReject}, {Set: "webrtc-guard", Kind: routing.MatchKeyword, Value: "stun", Action: routing.ActionReject}},
		"ai":           {{Set: "ai", Kind: routing.MatchSuffix, Value: "anthropic.com", Action: routing.ActionProxy}},
	}
	data, err := EncodeRouting(rulesBySet)
	if err != nil {
		t.Fatalf("EncodeRouting: %v", err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		t.Fatalf("routing json: %v", err)
	}
	wantTags := []string{"direct", "block", "block", "block", "proxy", "proxy", "block", "proxy", "direct", "direct", "proxy"}
	if len(items) != len(wantTags) {
		t.Fatalf("got %d routing items, want %d", len(items), len(wantTags))
	}
	for i, want := range wantTags {
		if items[i]["outboundTag"] != want {
			t.Fatalf("item %d outboundTag = %v, want %s", i, items[i]["outboundTag"], want)
		}
	}
	if items[1]["port"] != "3478" {
		t.Fatalf("webrtc port item = %v, want 3478", items[1]["port"])
	}
	if items[2]["domain"].([]any)[0] != "keyword:stun" {
		t.Fatalf("webrtc keyword item = %v", items[2]["domain"])
	}
	if items[len(items)-1]["port"] != "0-65535" {
		t.Fatalf("final item = %v", items[len(items)-1])
	}
}

func TestBundleEmitsThreeFiles(t *testing.T) {
	outs, err := NewBundle().EmitBundle(map[string][]routing.Rule{})
	if err != nil {
		t.Fatalf("EmitBundle: %v", err)
	}
	names := map[string]bool{}
	for _, o := range outs {
		names[o.Name] = true
	}
	for _, want := range []string{GeoSiteFile, GeoIPFile, RoutingFile} {
		if !names[want] {
			t.Fatalf("missing output %s", want)
		}
	}
}
