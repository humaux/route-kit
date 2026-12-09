package routing

import "testing"

func TestResolveFirstMatch(t *testing.T) {
	ai := Rule{Set: "ai", Kind: MatchSuffix, Value: "anthropic.com", Action: ActionProxy}
	adblock := Rule{Set: "reject", Kind: MatchSuffix, Value: "statsig.anthropic.com", Action: ActionReject}
	exactAPI := Rule{Set: "ai", Kind: MatchExact, Value: "api.anthropic.com", Action: ActionProxy}
	direct := Rule{Set: "direct", Kind: MatchSuffix, Value: "example.cn", Action: ActionDirect}
	datadogAI := Rule{Set: "ai", Kind: MatchExact, Value: "browser-intake-datadoghq.com", Action: ActionProxy}
	datadogReject := Rule{Set: "reject", Kind: MatchSuffix, Value: "browser-intake-datadoghq.com", Action: ActionReject}
	umengLog := Rule{Set: "reject", Kind: MatchExact, Value: "alog.umeng.com", Action: ActionReject}
	umengDirect := Rule{Set: "direct", Kind: MatchSuffix, Value: "umeng.com", Action: ActionDirect}
	gemini := Rule{Set: "ai", Kind: MatchSuffix, Value: "gemini.google.com", Action: ActionProxy}
	proxyGoogle := Rule{Set: "proxy", Kind: MatchSuffix, Value: "google.com", Action: ActionProxy}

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
		{"ai sub-service matches ai while parent stays proxy", []Rule{gemini, proxyGoogle}, "gemini.google.com", ActionProxy, "ai", false},
		{"parent domain stays proxy when only ai sub-service is listed", []Rule{gemini, proxyGoogle}, "www.google.com", ActionProxy, "proxy", false},
		{"exact ai telemetry host beats reject suffix", []Rule{datadogAI, datadogReject}, "browser-intake-datadoghq.com", ActionProxy, "ai", false},
		{"sibling datadog host is not swept into ai", []Rule{datadogAI}, "api.datadoghq.com", ActionProxy, "", true},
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
