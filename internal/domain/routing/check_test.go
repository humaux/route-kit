package routing

import "testing"

func TestCheck(t *testing.T) {
	rs := Ruleset{
		Rules: []Rule{
			{Set: "ai", Kind: MatchSuffix, Value: "anthropic.com", Action: ActionProxy},
			{Set: "reject", Kind: MatchSuffix, Value: "ads.example.com", Action: ActionReject},
		},
		Final: ActionProxy,
	}

	tests := []struct {
		name     string
		samples  []Sample
		wantMiss int
	}{
		{
			name: "all pass",
			samples: []Sample{
				{Host: "api.anthropic.com", Action: ActionProxy, Set: "ai"},
				{Host: "unmatched.invalid", Action: ActionProxy, Set: ""},
			},
			wantMiss: 0,
		},
		{
			name: "wrong action",
			samples: []Sample{
				{Host: "api.anthropic.com", Action: ActionReject, Set: "ai"},
			},
			wantMiss: 1,
		},
		{
			name: "wrong set",
			samples: []Sample{
				{Host: "api.anthropic.com", Action: ActionProxy, Set: "reject"},
			},
			wantMiss: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mismatches := Check(rs, tt.samples)
			if len(mismatches) != tt.wantMiss {
				t.Fatalf("got %d mismatches, want %d: %+v", len(mismatches), tt.wantMiss, mismatches)
			}
		})
	}
}
