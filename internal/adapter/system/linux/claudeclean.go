package linux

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
