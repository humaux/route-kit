package singbox

import (
	"encoding/json"
	"net/netip"
	"testing"

	"github.com/humaux/route-kit/internal/domain/routing"
)

func TestEmitDomainExactBytes(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchExact, Value: "exact.example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "another.org", Action: routing.ActionProxy},
	}
	data := Emit(rules)
	var rs ruleSetFile
	if err := json.Unmarshal(data, &rs); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if rs.Version != ruleSetVersion {
		t.Fatalf("version = %d, want %d", rs.Version, ruleSetVersion)
	}
	if len(rs.Rules) != 1 {
		t.Fatalf("rules count = %d, want 1", len(rs.Rules))
	}
	h := rs.Rules[0]
	if len(h.Domain) != 1 || h.Domain[0] != "exact.example.com" {
		t.Fatalf("domain = %v", h.Domain)
	}
	if len(h.DomainSuffix) != 2 {
		t.Fatalf("domain_suffix = %v", h.DomainSuffix)
	}
}

func TestEmitIPCIDR(t *testing.T) {
	p4, _ := netip.ParsePrefix("1.1.8.0/24")
	p6, _ := netip.ParsePrefix("2001:250::/30")
	rules := []routing.Rule{
		{Kind: routing.MatchCIDR, CIDR: p4, Action: routing.ActionDirect},
		{Kind: routing.MatchCIDR, CIDR: p6, Action: routing.ActionDirect},
	}
	data := Emit(rules)
	var rs ruleSetFile
	if err := json.Unmarshal(data, &rs); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	h := rs.Rules[0]
	if len(h.IPCidr) != 2 {
		t.Fatalf("ip_cidr = %v", h.IPCidr)
	}
}

func TestEmitWebRTC(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchPort, Port: 3478, Action: routing.ActionReject},
		{Kind: routing.MatchKeyword, Value: "stun", Action: routing.ActionReject},
	}
	data := Emit(rules)
	var rs ruleSetFile
	if err := json.Unmarshal(data, &rs); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(rs.Rules) != 2 {
		t.Fatalf("rules count = %d, want 2 (separate headless rules for OR semantics)", len(rs.Rules))
	}
	if len(rs.Rules[0].DomainKeyword) != 1 || rs.Rules[0].DomainKeyword[0] != "stun" || len(rs.Rules[0].Port) != 0 {
		t.Fatalf("rules[0] = %+v", rs.Rules[0])
	}
	if len(rs.Rules[1].Port) != 1 || rs.Rules[1].Port[0] != 3478 || len(rs.Rules[1].DomainKeyword) != 0 {
		t.Fatalf("rules[1] = %+v", rs.Rules[1])
	}
}

func TestEmitDeduplicates(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "EXAMPLE.COM", Action: routing.ActionProxy},
	}
	data := Emit(rules)
	var rs ruleSetFile
	if err := json.Unmarshal(data, &rs); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(rs.Rules[0].DomainSuffix) != 1 {
		t.Fatalf("expected 1 domain_suffix after dedupe, got %v", rs.Rules[0].DomainSuffix)
	}
}

func TestFileName(t *testing.T) {
	if FileName("ai") != "sing-box/ai.json" {
		t.Fatalf("FileName(ai) = %q", FileName("ai"))
	}
}

func TestEmitEndsWithNewline(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
	}
	data := Emit(rules)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		t.Fatal("output must end with newline")
	}
}
