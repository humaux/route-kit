package linux

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/humaux/route-kit/internal/adapter/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

func (a *Adapter) Check(ctx context.Context) (port.ProcessCheck, error) {
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil {
		dirs = []string{
			filepath.Join(home, ".claude"),
			filepath.Join(home, ".config", "Claude"),
		}
	}
	if a.ConfigDir != "" {
		dirs = append([]string{a.ConfigDir}, dirs...)
	}
	return claudeclean.CheckClaude(ctx,
		func(ctx context.Context) ([]string, error) {
			out, err := a.Run(ctx, "ps", "-axo", "comm=")
			if err != nil {
				return nil, err
			}
			return claudeclean.ClaudeProcesses(claudeclean.PSCommCandidates(string(out))), nil
		},
		func(ctx context.Context) ([]string, error) {
			return a.lsofNames(ctx, dirs)
		},
	)
}

func (a *Adapter) SetClaudeConfigDir(dir string) {
	a.ConfigDir = dir
}

func (a *Adapter) lsofNames(ctx context.Context, dirs []string) ([]string, error) {
	var names []string
	var lastErr error
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		out, err := a.Run(ctx, "lsof", "-n", "-w", "-F", "pc", "+c", "0", "+D", dir)
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				continue
			}
			lastErr = err
			continue
		}
		names = append(names, claudeclean.LsofCandidates(string(out))...)
	}
	if lastErr != nil && len(names) == 0 {
		return nil, lastErr
	}
	return claudeclean.ClaudeProcesses(names), nil
}
