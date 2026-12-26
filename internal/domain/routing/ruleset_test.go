package routing

import "testing"

func TestResolveFirstMatch(t *testing.T) {
	aiBlockStatsig := Rule{Set: "ai-block", Kind: MatchExact, Value: "statsig.anthropic.com", Action: ActionReject}
	ai := Rule{Set: "ai", Kind: MatchSuffix, Value: "anthropic.com", Action: ActionProxy}
	adblock := Rule{Set: "reject", Kind: MatchSuffix, Value: "statsig.anthropic.com", Action: ActionReject}
	exactAPI := Rule{Set: "ai", Kind: MatchExact, Value: "api.anthropic.com", Action: ActionProxy}
	direct := Rule{Set: "direct", Kind: MatchSuffix, Value: "example.cn", Action: ActionDirect}
	startup := Rule{Set: "direct", Kind: MatchExact, Value: "www.toutiao.com", Action: ActionDirect}
	umengLog := Rule{Set: "reject", Kind: MatchExact, Value: "alog.umeng.com", Action: ActionReject}
	umengDirect := Rule{Set: "direct", Kind: MatchSuffix, Value: "umeng.com", Action: ActionDirect}
	gemini := Rule{Set: "ai", Kind: MatchSuffix, Value: "gemini.google.com", Action: ActionProxy}
	proxyGoogle := Rule{Set: "proxy", Kind: MatchSuffix, Value: "google.com", Action: ActionProxy}
	proxyStunnel := Rule{Set: "proxy", Kind: MatchSuffix, Value: "stunnel.org", Action: ActionProxy}

	tests := []struct {
		name  string
		rules []Rule
		host  string
		want  Action
		set   string
		final bool
	}{
		{"ai-block before ai blocks statsig while api stays ai", []Rule{aiBlockStatsig, ai, adblock, direct}, "statsig.anthropic.com", ActionReject, "ai-block", false},
		{"ai-block exact does not block sibling anthropic host", []Rule{aiBlockStatsig, ai, adblock, direct}, "api.anthropic.com", ActionProxy, "ai", false},
		{"ai-block before ai blocks copilot telemetry while api stays ai", []Rule{{Set: "ai-block", Kind: MatchExact, Value: "telemetry.individual.githubcopilot.com", Action: ActionReject}, {Set: "ai", Kind: MatchSuffix, Value: "githubcopilot.com", Action: ActionProxy}}, "telemetry.individual.githubcopilot.com", ActionReject, "ai-block", false},
		{"ai-block exact copilot telemetry preserves sibling copilot api", []Rule{{Set: "ai-block", Kind: MatchExact, Value: "telemetry.individual.githubcopilot.com", Action: ActionReject}, {Set: "ai", Kind: MatchSuffix, Value: "githubcopilot.com", Action: ActionProxy}}, "api.githubcopilot.com", ActionProxy, "ai", false},
		{"exact tenant auth0 matches ai while broad auth0 stays proxy", []Rule{{Set: "ai", Kind: MatchExact, Value: "anthropic.auth0.com", Action: ActionProxy}, {Set: "proxy", Kind: MatchSuffix, Value: "auth0.com", Action: ActionProxy}}, "anthropic.auth0.com", ActionProxy, "ai", false},
		{"broad auth0 stays proxy when only anthropic tenant is in ai", []Rule{{Set: "ai", Kind: MatchExact, Value: "anthropic.auth0.com", Action: ActionProxy}, {Set: "proxy", Kind: MatchSuffix, Value: "auth0.com", Action: ActionProxy}}, "auth0.com", ActionProxy, "proxy", false},
		{"ai before reject keeps statsig proxied", []Rule{ai, adblock, direct}, "statsig.anthropic.com", ActionProxy, "ai", false},
		{"reject before ai blocks statsig", []Rule{adblock, ai, direct}, "statsig.anthropic.com", ActionReject, "reject", false},
		{"exact reject blocks analytics while sibling stays direct", []Rule{umengLog, umengDirect}, "alog.umeng.com", ActionReject, "reject", false},
		{"sibling subdomain stays direct when reject is exact", []Rule{umengLog, umengDirect}, "msg.umeng.com", ActionDirect, "direct", false},
		{"exact umeng ulogs reject wins over umeng.com direct", []Rule{{Set: "reject", Kind: MatchExact, Value: "ulogs.umeng.com", Action: ActionReject}, umengDirect}, "ulogs.umeng.com", ActionReject, "reject", false},
		{"exact baidu analytics reject wins over baidu.com direct while www stays direct", []Rule{{Set: "reject", Kind: MatchExact, Value: "hmma.baidu.com", Action: ActionReject}, {Set: "direct", Kind: MatchSuffix, Value: "baidu.com", Action: ActionDirect}}, "hmma.baidu.com", ActionReject, "reject", false},
		{"baidu www stays direct when only hmma is rejected", []Rule{{Set: "reject", Kind: MatchExact, Value: "hmma.baidu.com", Action: ActionReject}, {Set: "direct", Kind: MatchSuffix, Value: "baidu.com", Action: ActionDirect}}, "www.baidu.com", ActionDirect, "direct", false},
		{"exact WeChat ad reject wins over qq.com direct", []Rule{{Set: "reject", Kind: MatchExact, Value: "ad.weixin.qq.com", Action: ActionReject}, {Set: "direct", Kind: MatchSuffix, Value: "qq.com", Action: ActionDirect}}, "ad.weixin.qq.com", ActionReject, "reject", false},
		{"WeChat sibling stays direct when only the ad host is rejected", []Rule{{Set: "reject", Kind: MatchExact, Value: "ad.weixin.qq.com", Action: ActionReject}, {Set: "direct", Kind: MatchSuffix, Value: "qq.com", Action: ActionDirect}}, "mp.weixin.qq.com", ActionDirect, "direct", false},
		{"ai sub-service matches ai while parent stays proxy", []Rule{gemini, proxyGoogle}, "gemini.google.com", ActionProxy, "ai", false},
		{"stun substring in a proxy domain does not hit webrtc-guard", []Rule{proxyStunnel}, "stunnel.org", ActionProxy, "proxy", false},
		{"parent domain stays proxy when only ai sub-service is listed", []Rule{gemini, proxyGoogle}, "www.google.com", ActionProxy, "proxy", false},
		{"suffix ignores lookalike domain", []Rule{ai}, "notanthropic.com", ActionProxy, "", true},
		{"suffix matches apex with case and trailing dot", []Rule{ai}, "ANTHROPIC.COM.", ActionProxy, "ai", false},
		{"exact does not match subdomain", []Rule{exactAPI}, "x.api.anthropic.com", ActionProxy, "", true},
		{"direct set wins for its suffix", []Rule{ai, direct}, "www.example.cn", ActionDirect, "direct", false},
		{"startup host is direct", []Rule{startup}, "www.toutiao.com", ActionDirect, "direct", false},
		{"startup host excludes subdomains", []Rule{startup}, "other.www.toutiao.com", ActionProxy, "", true},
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

func TestStartupGuardFirstMatch(t *testing.T) {
	const host = "www.toutiao.com"
	rs := Build([]SetRules{
		{ID: "direct", Rules: []Rule{{Set: "direct", Kind: MatchExact, Value: host, Action: ActionDirect}}},
		{ID: "webrtc-guard", Rules: []Rule{{Set: "webrtc-guard", Kind: MatchPort, Port: 3478, Action: ActionReject}}},
	})
	mismatches := Check(rs, []Sample{
		{Host: host, Port: 3478, Action: ActionReject, Set: "webrtc-guard"},
		{Host: host, Port: 3479, Action: ActionDirect, Set: "direct"},
		{Host: "off-list.example", Port: 3479, Action: ActionProxy},
	})
	if len(mismatches) != 0 {
		t.Fatalf("startup first match: %+v", mismatches)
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
