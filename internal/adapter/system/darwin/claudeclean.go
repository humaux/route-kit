package darwin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/humaux/route-kit/internal/adapter/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

func (a *Adapter) Check(ctx context.Context) (port.ProcessCheck, error) {
	dirs := claudeDataDirs()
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

func claudeDataDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(home, ".claude"),
		filepath.Join(home, "Library", "Application Support", "Claude"),
	}
}

func (a *Adapter) lsofNames(ctx context.Context, dirs []string) ([]string, error) {
	var names []string
	ran := false
	var lastErr error
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		ran = true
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
	if lastErr != nil && !ran {
		return nil, lastErr
	}
	if lastErr != nil && len(names) == 0 {
		return nil, lastErr
	}
	return claudeclean.ClaudeProcesses(names), nil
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
