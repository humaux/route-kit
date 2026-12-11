package darwin

import (
	"context"
	"fmt"

	"github.com/humaux/route-kit/internal/adapter/claudeclean"
)

func (a *Adapter) Running(ctx context.Context) ([]string, error) {
	out, err := a.Run(ctx, "ps", "-axo", "comm=")
	if err != nil {
		return nil, fmt.Errorf("claudeclean: ps: %w", err)
	}
	return claudeclean.ClaudeProcesses(claudeclean.PSCommCandidates(string(out))), nil
}

func (a *Adapter) Exists(ctx context.Context, service string) (bool, error) {
	if _, err := a.Run(ctx, "security", "find-generic-password", "-s", service); err != nil {
		return false, nil
	}
	return true, nil
}

func (a *Adapter) Delete(ctx context.Context, service string) error {
	if _, err := a.Run(ctx, "security", "delete-generic-password", "-s", service); err != nil {
		return fmt.Errorf("claudeclean: delete keychain entry %s: %w", service, err)
	}
	return nil
}
