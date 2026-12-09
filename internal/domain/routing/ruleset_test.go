package routing

import "testing"

func TestResolveFirstMatch(t *testing.T) {
	ai := Rule{Set: "ai", Kind: MatchSuffix, Value: "anthropic.com", Action: ActionProxy}
	adblock := Rule{Set: "reject", Kind: MatchSuffix, Value: "statsig.anthropic.com", Action: ActionReject}
	exactAPI := Rule{Set: "ai", Kind: MatchExact, Value: "api.anthropic.com", Action: ActionProxy}
	direct := Rule{Set: "direct", Kind: MatchSuffix, Value: "example.cn", Action: ActionDirect}
	umengLog := Rule{Set: "reject", Kind: MatchExact, Value: "alog.umeng.com", Action: ActionReject}
	umengDirect := Rule{Set: "direct", Kind: MatchSuffix, Value: "umeng.com", Action: ActionDirect}

	tests := []struct {
		name  string
		rules []Rule
		host  string
		want  Action
		set   string
		final bool
	}{
		{"ai before reject keeps statsig proxied", []Rule{ai, adblock, direct}, "statsig.anthropic.com", ActionProxy, "ai", false},
		{"reject before ai blocks statsig", []Rule{adblock, ai, direct}, "statsig.anthropic.com", ActionReject, "reject", false},
		{"exact reject blocks analytics while sibling stays direct", []Rule{umengLog, umengDirect}, "alog.umeng.com", ActionReject, "reject", false},
		{"sibling subdomain stays direct when reject is exact", []Rule{umengLog, umengDirect}, "msg.umeng.com", ActionDirect, "direct", false},
		{"suffix ignores lookalike domain", []Rule{ai}, "notanthropic.com", ActionProxy, "", true},
		{"suffix matches apex with case and trailing dot", []Rule{ai}, "ANTHROPIC.COM.", ActionProxy, "ai", false},
		{"exact does not match subdomain", []Rule{exactAPI}, "x.api.anthropic.com", ActionProxy, "", true},
		{"direct set wins for its suffix", []Rule{ai, direct}, "www.example.cn", ActionDirect, "direct", false},
		{"empty host falls to final", []Rule{ai}, "", ActionProxy, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Ruleset{Rules: tt.rules, Final: ActionProxy}.Resolve(tt.host)
			if got.Action != tt.want || got.Set != tt.set || got.Final != tt.final {
				t.Fatalf("Resolve(%q) = {%v %q final=%v}, want {%v %q final=%v}",
					tt.host, got.Action, got.Set, got.Final, tt.want, tt.set, tt.final)
			}
		})
	}
}

func TestActionNames(t *testing.T) {
	for a, want := range map[Action]string{ActionDirect: "DIRECT", ActionProxy: "PROXY", ActionReject: "REJECT"} {
		if !a.Valid() || a.String() != want {
			t.Fatalf("%d: valid=%v name=%q, want %q", int(a), a.Valid(), a.String(), want)
		}
	}
	if Action(0).Valid() {
		t.Fatal("zero Action must be invalid")
	}
}
