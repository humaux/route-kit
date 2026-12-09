package mihomo

import (
	"net/netip"
	"testing"

	"github.com/humaux/route-kit/internal/domain/routing"
)

func TestEmitExactBytes(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchExact, Value: "exact.example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "another.org", Action: routing.ActionProxy},
	}
	want := "+.another.org\n+.example.com\nexact.example.com\n"
	got := string(EmitDomain(rules))
	if got != want {
		t.Fatalf("EmitDomain() =\n%q\nwant\n%q", got, want)
	}
}

func TestEmitDeduplicates(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "EXAMPLE.COM", Action: routing.ActionProxy},
	}
	got := EmitDomain(rules)
	want := "+.example.com\n"
	if string(got) != want {
		t.Fatalf("EmitDomain() = %q, want %q", got, want)
	}
}

func TestEmitEmpty(t *testing.T) {
	got := EmitDomain(nil)
	if len(got) != 0 {
		t.Fatalf("EmitDomain(nil) = %q, want empty", got)
	}
}

func TestFileName(t *testing.T) {
	if FileName("ai") != "mihomo/ai.list" {
		t.Fatalf("FileName(ai) = %q", FileName("ai"))
	}
}

func TestEmitIPCIDRExactBytes(t *testing.T) {
	p1, _ := netip.ParsePrefix("1.1.8.0/24")
	p2, _ := netip.ParsePrefix("2001:250::/30")
	rules := []routing.Rule{
		{Kind: routing.MatchCIDR, CIDR: p1, Action: routing.ActionDirect},
		{Kind: routing.MatchCIDR, CIDR: p2, Action: routing.ActionDirect},
	}
	want := "1.1.8.0/24\n2001:250::/30\n"
	got := string(EmitIPCIDR(rules))
	if got != want {
		t.Fatalf("EmitIPCIDR() =\n%q\nwant\n%q", got, want)
	}
}

func TestEmitClassicalExactBytes(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchPort, Port: 3478, Action: routing.ActionReject},
		{Kind: routing.MatchKeyword, Value: "stun", Action: routing.ActionReject},
	}
	want := "DOMAIN-KEYWORD,stun\nDST-PORT,3478\n"
	got := string(EmitClassical(rules))
	if got != want {
		t.Fatalf("EmitClassical() =\n%q\nwant\n%q", got, want)
	}
}

func TestEmitterDispatch(t *testing.T) {
	e := NewEmitter()
	p1, _ := netip.ParsePrefix("1.0.0.0/8")
	cidrRules := []routing.Rule{{Kind: routing.MatchCIDR, CIDR: p1, Action: routing.ActionDirect}}
	name, data := e.Emit("cn-ip", cidrRules)
	if name != "mihomo/cn-ip.list" {
		t.Fatalf("cn-ip name = %q", name)
	}
	if string(data) != "1.0.0.0/8\n" {
		t.Fatalf("cn-ip data = %q", data)
	}

	portRules := []routing.Rule{{Kind: routing.MatchPort, Port: 3478, Action: routing.ActionReject}}
	name2, data2 := e.Emit("webrtc-guard", portRules)
	if name2 != "mihomo/webrtc-guard.list" {
		t.Fatalf("webrtc-guard name = %q", name2)
	}
	if string(data2) != "DST-PORT,3478\n" {
		t.Fatalf("webrtc-guard data = %q", data2)
	}
}
