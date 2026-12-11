package claudeclean

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/port"
)

func probe(names []string, err error) Probe {
	return func(ctx context.Context) ([]string, error) {
		if err != nil {
			return nil, err
		}
		return names, nil
	}
}

func TestCheckClaudeFallsBackToLsof(t *testing.T) {
	psErr := errors.New("fork/exec /bin/ps: operation not permitted")
	got, err := CheckClaude(context.Background(), probe(nil, psErr), probe([]string{"claude"}, nil))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.Method != "lsof" {
		t.Fatalf("method = %s, want lsof", got.Method)
	}
	if len(got.Running) != 1 || got.Running[0] != "claude" {
		t.Fatalf("running = %v, want [claude]", got.Running)
	}
}

func TestCheckClaudeFailsWhenBothProbesFail(t *testing.T) {
	_, err := CheckClaude(context.Background(),
		probe(nil, errors.New("ps denied")),
		probe(nil, errors.New("lsof denied")))
	if !errors.Is(err, port.ErrProcessCheckUnavailable) {
		t.Fatalf("err = %v, want ErrProcessCheckUnavailable", err)
	}
	msg := err.Error()
	for _, want := range []string{"ps failed: ps denied", "lsof failed: lsof denied"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("err %q does not mention %q", msg, want)
		}
	}
}

func TestCheckClaudeReportsUnavailableProbe(t *testing.T) {
	_, err := CheckClaude(context.Background(), probe(nil, errors.New("tasklist denied")), nil)
	if !errors.Is(err, port.ErrProcessCheckUnavailable) {
		t.Fatalf("err = %v, want ErrProcessCheckUnavailable", err)
	}
	if !strings.Contains(err.Error(), "lsof is not available on this platform") {
		t.Fatalf("err %q does not explain the missing probe", err.Error())
	}
}

func TestCheckClaudeRunsBothProbesWhenNeitherMatches(t *testing.T) {
	lsofCalls := 0
	lsof := func(ctx context.Context) ([]string, error) {
		lsofCalls++
		return nil, nil
	}
	got, err := CheckClaude(context.Background(), probe(nil, nil), lsof)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.Method != "ps+lsof" {
		t.Fatalf("method = %s, want ps+lsof", got.Method)
	}
	if lsofCalls != 1 {
		t.Fatalf("lsof calls = %d, want 1", lsofCalls)
	}
}

func TestCheckClaudeStopsAtPSMatch(t *testing.T) {
	lsofCalls := 0
	lsof := func(ctx context.Context) ([]string, error) {
		lsofCalls++
		return nil, nil
	}
	got, err := CheckClaude(context.Background(), probe([]string{"claude"}, nil), lsof)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.Method != "ps" {
		t.Fatalf("method = %s, want ps", got.Method)
	}
	if lsofCalls != 0 {
		t.Fatalf("lsof calls = %d, want 0 once ps matched", lsofCalls)
	}
}

func TestCheckClaudeKeepsPSResultWhenLsofFails(t *testing.T) {
	got, err := CheckClaude(context.Background(), probe(nil, nil), probe(nil, errors.New("lsof denied")))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.Method != "ps" {
		t.Fatalf("method = %s, want ps", got.Method)
	}
}

func TestCheckClaudePrefersLsofOnlyWhenItMatches(t *testing.T) {
	got, err := CheckClaude(context.Background(), probe(nil, errors.New("ps denied")), probe(nil, nil))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.Method != "lsof" {
		t.Fatalf("method = %s, want lsof", got.Method)
	}
}

func TestLsofCandidates(t *testing.T) {
	out := "p123\ncclaude\nn/Users/x/.claude/cache/a\np456\ncClaude\np789\ncchrome\n"
	got := LsofCandidates(out)
	want := []string{"claude", "Claude", "chrome"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if names := ClaudeProcesses(got); len(names) != 2 || names[0] != "Claude" || names[1] != "claude" {
		t.Fatalf("ClaudeProcesses = %v, want [Claude claude]", names)
	}
}
