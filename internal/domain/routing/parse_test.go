package routing

import "testing"

func TestParseUpstream(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantRules   int
		wantSkipped int
		check       func(t *testing.T, rules []Rule)
	}{
		{
			name:        "bare domain becomes suffix",
			input:       "example.com\n",
			wantRules:   1,
			wantSkipped: 0,
			check: func(t *testing.T, rules []Rule) {
				if rules[0].Kind != MatchSuffix || rules[0].Value != "example.com" {
					t.Fatalf("got %+v", rules[0])
				}
			},
		},
		{
			name:        "full: prefix becomes exact",
			input:       "full:sub.example.com\n",
			wantRules:   1,
			wantSkipped: 0,
			check: func(t *testing.T, rules []Rule) {
				if rules[0].Kind != MatchExact || rules[0].Value != "sub.example.com" {
					t.Fatalf("got %+v", rules[0])
				}
			},
		},
		{
			name:        "domain: prefix becomes suffix",
			input:       "domain:local\n",
			wantRules:   1,
			wantSkipped: 0,
			check: func(t *testing.T, rules []Rule) {
				if rules[0].Kind != MatchSuffix || rules[0].Value != "local" {
					t.Fatalf("got %+v", rules[0])
				}
			},
		},
		{
			name:        "keyword: line is skipped",
			input:       "keyword:ad\n",
			wantRules:   0,
			wantSkipped: 1,
		},
		{
			name:        "regexp: line is skipped",
			input:       "regexp:^ad\\..*$\n",
			wantRules:   0,
			wantSkipped: 1,
		},
		{
			name:        "hash comment is ignored",
			input:       "# comment\nexample.com\n",
			wantRules:   1,
			wantSkipped: 0,
		},
		{
			name:        "blank lines are ignored",
			input:       "\nexample.com\n\n",
			wantRules:   1,
			wantSkipped: 0,
		},
		{
			name:        "@attr tag is stripped",
			input:       "example.com @cn\n",
			wantRules:   1,
			wantSkipped: 0,
			check: func(t *testing.T, rules []Rule) {
				if rules[0].Value != "example.com" {
					t.Fatalf("got value %q", rules[0].Value)
				}
			},
		},
		{
			name:        "action is set on rule",
			input:       "example.com\n",
			wantRules:   1,
			wantSkipped: 0,
			check: func(t *testing.T, rules []Rule) {
				if rules[0].Action != ActionDirect {
					t.Fatalf("got action %v", rules[0].Action)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pr := ParseUpstream("direct", ActionDirect, []byte(tt.input))
			if len(pr.Rules) != tt.wantRules {
				t.Fatalf("rules: got %d, want %d", len(pr.Rules), tt.wantRules)
			}
			if pr.Skipped != tt.wantSkipped {
				t.Fatalf("skipped: got %d, want %d", pr.Skipped, tt.wantSkipped)
			}
			if tt.check != nil {
				tt.check(t, pr.Rules)
			}
		})
	}
}
