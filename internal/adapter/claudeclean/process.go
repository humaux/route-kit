package claudeclean

import (
	"path/filepath"
	"sort"
	"strings"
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
