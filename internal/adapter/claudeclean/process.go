package claudeclean

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/humaux/route-kit/internal/port"
)

var claudeProcessNames = map[string]struct{}{
	"claude":                   {},
	"claude.exe":               {},
	"claude helper":            {},
	"claude helper (gpu)":      {},
	"claude helper (renderer)": {},
	"claude helper (plugin)":   {},
}

func ClaudeProcesses(candidates []string) []string {
	seen := make(map[string]struct{}, len(candidates))
	var out []string
	for _, c := range candidates {
		name := strings.TrimSpace(c)
		if name == "" {
			continue
		}
		base := strings.ToLower(filepath.Base(name))
		matched := false
		if _, ok := claudeProcessNames[base]; ok {
			matched = true
		}
		if !matched && strings.Contains(name, "Claude.app/Contents/MacOS/") {
			matched = true
		}
		if !matched {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func PSCommCandidates(out string) []string {
	var candidates []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			candidates = append(candidates, line)
		}
	}
	return candidates
}

func TasklistCandidates(out string) []string {
	var candidates []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.Index(line, `","`); idx > 0 {
			candidates = append(candidates, strings.TrimPrefix(line[:idx], `"`))
		}
	}
	return candidates
}

func LsofCandidates(out string) []string {
	var candidates []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "c") && len(line) > 1 {
			candidates = append(candidates, line[1:])
		}
	}
	return candidates
}

type Probe func(ctx context.Context) ([]string, error)

func CheckClaude(ctx context.Context, ps, lsof Probe) (port.ProcessCheck, error) {
	var psOK, lsofOK bool
	var psErr, lsofErr error

	if ps != nil {
		running, err := ps(ctx)
		if err != nil {
			psErr = err
		} else {
			psOK = true
			if len(running) > 0 {
				return port.ProcessCheck{Method: "ps", Running: running}, nil
			}
		}
	}
	if lsof != nil {
		running, err := lsof(ctx)
		if err != nil {
			lsofErr = err
		} else {
			lsofOK = true
			if len(running) > 0 {
				return port.ProcessCheck{Method: "lsof", Running: running}, nil
			}
		}
	}

	switch {
	case psOK && lsofOK:
		return port.ProcessCheck{Method: "ps+lsof"}, nil
	case psOK:
		return port.ProcessCheck{Method: "ps"}, nil
	case lsofOK:
		return port.ProcessCheck{Method: "lsof"}, nil
	}
	return port.ProcessCheck{}, fmt.Errorf("%w: ps %s; lsof %s",
		port.ErrProcessCheckUnavailable, probeReason(ps, psErr), probeReason(lsof, lsofErr))
}

func probeReason(probe Probe, err error) string {
	if probe == nil {
		return "is not available on this platform"
	}
	return "failed: " + err.Error()
}
