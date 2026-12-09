package mihomo

import (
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
	got := string(Emit(rules))
	if got != want {
		t.Fatalf("Emit() =\n%q\nwant\n%q", got, want)
	}
}

func TestEmitDeduplicates(t *testing.T) {
	rules := []routing.Rule{
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "example.com", Action: routing.ActionProxy},
		{Kind: routing.MatchSuffix, Value: "EXAMPLE.COM", Action: routing.ActionProxy},
	}
	got := Emit(rules)
	want := "+.example.com\n"
	if string(got) != want {
		t.Fatalf("Emit() = %q, want %q", got, want)
	}
}

func TestEmitEmpty(t *testing.T) {
	got := Emit(nil)
	if len(got) != 0 {
		t.Fatalf("Emit(nil) = %q, want empty", got)
	}
}

func TestFileName(t *testing.T) {
	if FileName("ai") != "mihomo/ai.list" {
		t.Fatalf("FileName(ai) = %q", FileName("ai"))
	}
}
