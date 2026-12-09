package surge

import (
	"net/netip"
	"testing"

	"github.com/humaux/route-kit/internal/domain/routing"
)

func TestEmitDomainSetExactBytes(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchExact, Value: "exact.example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "another.org", Action: routing.ActionProxy},
	}
	want := ".another.org\n.example.com\nexact.example.com\n"
	got := string(EmitDomainSet(rules))
	if got != want {
		t.Fatalf("EmitDomainSet() =\n%q\nwant\n%q", got, want)
	}
}

func TestEmitDomainSetDeduplicates(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "EXAMPLE.COM", Action: routing.ActionProxy},
	}
	got := EmitDomainSet(rules)
	want := ".example.com\n"
	if string(got) != want {
		t.Fatalf("EmitDomainSet() = %q, want %q", got, want)
	}
}

func TestEmitRuleSetCIDR(t *testing.T) {
	p4, _ := netip.ParsePrefix("1.1.8.0/24")
	p6, _ := netip.ParsePrefix("2001:250::/30")
	rules := []routing.Rule{
		{Kind: routing.MatchCIDR, CIDR: p4, Action: routing.ActionDirect},
		{Kind: routing.MatchCIDR, CIDR: p6, Action: routing.ActionDirect},
	}
	want := "IP-CIDR,1.1.8.0/24,no-resolve\nIP-CIDR6,2001:250::/30,no-resolve\n"
	got := string(EmitRuleSet("cn-ip", rules))
	if got != want {
		t.Fatalf("EmitRuleSet(cn-ip) =\n%q\nwant\n%q", got, want)
	}
}

func TestEmitRuleSetWebRTC(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchPort, Port: 3478, Action: routing.ActionReject},
		{Kind: routing.MatchKeyword, Value: "stun", Action: routing.ActionReject},
	}
	want := "DEST-PORT,3478\nDOMAIN-KEYWORD,stun\n"
	got := string(EmitRuleSet("webrtc-guard", rules))
	if got != want {
		t.Fatalf("EmitRuleSet(webrtc-guard) =\n%q\nwant\n%q", got, want)
	}
}

func TestEmitterDispatch(t *testing.T) {
	e := NewEmitter()

	domainRules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "anthropic.com", Action: routing.ActionProxy},
	}
	name, data := e.Emit("ai", domainRules)
	if name != "surge/ai.txt" {
		t.Fatalf("ai name = %q", name)
	}
	if string(data) != ".anthropic.com\n" {
		t.Fatalf("ai data = %q", data)
	}

	p4, _ := netip.ParsePrefix("1.1.8.0/24")
	cidrRules := []routing.Rule{{Kind: routing.MatchCIDR, CIDR: p4, Action: routing.ActionDirect}}
	name2, _ := e.Emit("cn-ip", cidrRules)
	if name2 != "surge/cn-ip.list" {
		t.Fatalf("cn-ip name = %q", name2)
	}

	name3, _ := e.Emit("webrtc-guard", nil)
	if name3 != "surge/webrtc-guard.list" {
		t.Fatalf("webrtc-guard name = %q", name3)
	}
}
