package windows

import (
	"context"
	"fmt"

	"github.com/humaux/route-kit/internal/adapter/claudeclean"
)

func (a *Adapter) Running(ctx context.Context) ([]string, error) {
	out, err := a.Run(ctx, "tasklist", "/FO", "CSV", "/NH")
	if err != nil {
		return nil, fmt.Errorf("claudeclean: tasklist: %w", err)
	}
	return claudeclean.ClaudeProcesses(claudeclean.TasklistCandidates(string(out))), nil
}
