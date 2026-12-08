package routing

import "testing"

func TestBuildOrder(t *testing.T) {
	aiRules := []Rule{
		{Set: "ai", Kind: MatchSuffix, Value: "anthropic.com", Action: ActionProxy},
		{Set: "ai", Kind: MatchExact, Value: "cdn.usefathom.com", Action: ActionProxy},
	}
	rejectRules := []Rule{
		{Set: "reject", Kind: MatchExact, Value: "cdn.usefathom.com", Action: ActionReject},
		{Set: "reject", Kind: MatchSuffix, Value: "statsig.anthropic.com", Action: ActionReject},
	}
	sets := []SetRules{
		{ID: "ai", Rules: aiRules},
		{ID: "reject", Rules: rejectRules},
	}
	rs := Build(sets)

	tests := []struct {
		host       string
		wantAction Action
		wantSet    string
	}{
		{"statsig.anthropic.com", ActionProxy, "ai"},
		{"cdn.usefathom.com", ActionProxy, "ai"},
		{"api.anthropic.com", ActionProxy, "ai"},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			got := rs.Resolve(tt.host)
			if got.Action != tt.wantAction || got.Set != tt.wantSet {
				t.Fatalf("Resolve(%q) = {%v %q}, want {%v %q}",
					tt.host, got.Action, got.Set, tt.wantAction, tt.wantSet)
			}
		})
	}
}

func TestBuildDedupe(t *testing.T) {
	rules := []Rule{
		{Set: "proxy", Kind: MatchSuffix, Value: "example.com", Action: ActionProxy},
		{Set: "proxy", Kind: MatchSuffix, Value: "example.com", Action: ActionProxy},
		{Set: "proxy", Kind: MatchSuffix, Value: "EXAMPLE.COM", Action: ActionProxy},
	}
	sets := []SetRules{{ID: "proxy", Rules: rules}}
	rs := Build(sets)
	count := 0
	for _, r := range rs.Rules {
		if r.Set == "proxy" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 rule after dedupe, got %d", count)
	}
}
