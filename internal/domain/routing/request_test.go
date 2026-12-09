package routing

import (
	"net/netip"
	"testing"
)

func TestResolveRequest(t *testing.T) {
	p1, _ := netip.ParsePrefix("1.1.8.0/24")
	p6, _ := netip.ParsePrefix("2001:250::/30")

	cidrRule := Rule{Set: "cn-ip", Kind: MatchCIDR, CIDR: p1, Action: ActionDirect}
	cidr6Rule := Rule{Set: "cn-ip", Kind: MatchCIDR, CIDR: p6, Action: ActionDirect}
	portRule := Rule{Set: "webrtc-guard", Kind: MatchPort, Port: 3478, Action: ActionReject}
	kwRule := Rule{Set: "webrtc-guard", Kind: MatchKeyword, Value: "stun", Action: ActionReject}
	aiRule := Rule{Set: "ai", Kind: MatchSuffix, Value: "anthropic.com", Action: ActionProxy}

	rs := Ruleset{
		Rules: []Rule{portRule, kwRule, aiRule, cidrRule, cidr6Rule},
		Final: ActionProxy,
	}

	tests := []struct {
		name       string
		req        Request
		wantAction Action
		wantSet    string
		wantFinal  bool
	}{
		{
			name:       "port match",
			req:        Request{Port: 3478},
			wantAction: ActionReject,
			wantSet:    "webrtc-guard",
		},
		{
			name:       "keyword match",
			req:        Request{Host: "stun.l.google.com"},
			wantAction: ActionReject,
			wantSet:    "webrtc-guard",
		},
		{
			name:       "port 19302 not in this ruleset falls to final",
			req:        Request{Port: 19302},
			wantAction: ActionProxy,
			wantFinal:  true,
		},
		{
			name:       "ipv4 cidr match",
			req:        Request{IP: netip.MustParseAddr("1.1.8.5")},
			wantAction: ActionDirect,
			wantSet:    "cn-ip",
		},
		{
			name:       "ipv6 cidr match",
			req:        Request{IP: netip.MustParseAddr("2001:250::1")},
			wantAction: ActionDirect,
			wantSet:    "cn-ip",
		},
		{
			name:       "cidr no match returns final",
			req:        Request{IP: netip.MustParseAddr("198.51.100.7")},
			wantAction: ActionProxy,
			wantFinal:  true,
		},
		{
			name:       "invalid ip skips cidr rule",
			req:        Request{},
			wantAction: ActionProxy,
			wantFinal:  true,
		},
		{
			name:       "domain match still works",
			req:        Request{Host: "api.anthropic.com"},
			wantAction: ActionProxy,
			wantSet:    "ai",
		},
		{
			name:       "port 3478 and stun host: port rule fires first",
			req:        Request{Host: "stun.l.google.com", Port: 3478},
			wantAction: ActionReject,
			wantSet:    "webrtc-guard",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rs.ResolveRequest(tt.req)
			if got.Action != tt.wantAction || got.Set != tt.wantSet || got.Final != tt.wantFinal {
				t.Fatalf("ResolveRequest(%+v) = {%v %q final=%v}, want {%v %q final=%v}",
					tt.req, got.Action, got.Set, got.Final,
					tt.wantAction, tt.wantSet, tt.wantFinal)
			}
		})
	}
}

func TestParseCIDRValid(t *testing.T) {
	data := []byte("1.1.8.0/24\n2001:250::/30\n")
	rules, err := ParseCIDR("cn-ip", ActionDirect, data)
	if err != nil {
		t.Fatalf("ParseCIDR: %v", err)
	}
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2", len(rules))
	}
	if rules[0].Kind != MatchCIDR {
		t.Fatal("rule 0 should be MatchCIDR")
	}
	if rules[1].CIDR.Addr().Is4() {
		t.Fatal("rule 1 should be IPv6")
	}
}

func TestParseCIDRInvalid(t *testing.T) {
	data := []byte("1.1.8.0/24\nnotacidr\n")
	_, err := ParseCIDR("cn-ip", ActionDirect, data)
	if err == nil {
		t.Fatal("expected error on invalid CIDR")
	}
}
