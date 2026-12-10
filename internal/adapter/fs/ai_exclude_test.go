package fs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/routing"
)

type aiExcludeEntry struct {
	Domain string `json:"domain"`
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

func TestAISetRespectsExcludeList(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	aiRules, err := New().ReadAI(filepath.Join(root, "data", "sets", "ai.json"))
	if err != nil {
		t.Fatalf("ReadAI: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "data", "sets", "ai-exclude.json"))
	if err != nil {
		t.Fatalf("read ai-exclude.json: %v", err)
	}
	var excludes []aiExcludeEntry
	if err := json.Unmarshal(raw, &excludes); err != nil {
		t.Fatalf("parse ai-exclude.json: %v", err)
	}
	if len(excludes) == 0 {
		t.Fatal("ai-exclude.json must not be empty")
	}
	for _, r := range aiRules {
		val := routing.Normalize(r.Value)
		for _, ex := range excludes {
			dom := routing.Normalize(ex.Domain)
			switch ex.Scope {
			case "suffix":
				if r.Kind == routing.MatchSuffix && val == dom {
					t.Errorf("ai.json contains excluded broad suffix %q (%s)", dom, ex.Reason)
				}
			case "any":
				if val == dom || strings.HasSuffix(val, "."+dom) {
					t.Errorf("ai.json contains excluded domain %q matching %q (%s)", val, dom, ex.Reason)
				}
			default:
				t.Fatalf("unknown exclude scope %q for %q", ex.Scope, ex.Domain)
			}
		}
	}
}

func TestAIAndAIBlockDoNotOverlap(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	a := New()
	aiRules, err := a.ReadAI(filepath.Join(root, "data", "sets", "ai.json"))
	if err != nil {
		t.Fatalf("ReadAI: %v", err)
	}
	blockRules, err := a.ReadAIBlock(filepath.Join(root, "data", "sets", "ai-block.json"))
	if err != nil {
		t.Fatalf("ReadAIBlock: %v", err)
	}
	if len(blockRules) == 0 {
		t.Fatal("ai-block.json must not be empty")
	}
	aiSeen := make(map[string]struct{}, len(aiRules))
	for _, r := range aiRules {
		aiSeen[routing.Normalize(r.Value)] = struct{}{}
	}
	for _, r := range blockRules {
		if r.Kind != routing.MatchExact {
			t.Errorf("ai-block.json entry %q must be kind exact, got %v", r.Value, r.Kind)
		}
		v := routing.Normalize(r.Value)
		if _, dup := aiSeen[v]; dup {
			t.Errorf("domain %q appears in both ai.json and ai-block.json", v)
		}
	}
}
