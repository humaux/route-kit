package windows

import (
	"context"

	"github.com/humaux/route-kit/internal/adapter/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

func (a *Adapter) Check(ctx context.Context) (port.ProcessCheck, error) {
	return claudeclean.CheckClaude(ctx,
		func(ctx context.Context) ([]string, error) {
			out, err := a.Run(ctx, "tasklist", "/FO", "CSV", "/NH")
			if err != nil {
				return nil, err
			}
			return claudeclean.ClaudeProcesses(claudeclean.TasklistCandidates(string(out))), nil
		},
		nil,
	)
}
