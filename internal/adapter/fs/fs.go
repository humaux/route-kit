package fs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

type lockFile struct {
	SchemaVersion int              `json:"schema_version"`
	Sources       []lockFileSource `json:"sources"`
}

type lockFileSource struct {
	ID     string `json:"id"`
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func (a *Adapter) ReadLock(path string) (port.Lock, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return port.Lock{}, fmt.Errorf("lock: read %s: %w", path, err)
	}
	var lf lockFile
	if err := json.Unmarshal(data, &lf); err != nil {
		return port.Lock{}, fmt.Errorf("lock: parse %s: %w", path, err)
	}
	lock := port.Lock{SchemaVersion: lf.SchemaVersion}
	for _, s := range lf.Sources {
		lock.Sources = append(lock.Sources, port.LockEntry{
			ID:     s.ID,
			Repo:   s.Repo,
			Commit: s.Commit,
			Path:   s.Path,
			SHA256: s.SHA256,
		})
	}
	return lock, nil
}

type aiEntry struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Added  string `json:"added"`
}

func (a *Adapter) ReadAI(path string) ([]routing.Rule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ai: read %s: %w", path, err)
	}
	var entries []aiEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("ai: parse %s: %w", path, err)
	}
	rules := make([]routing.Rule, 0, len(entries))
	for _, e := range entries {
		var kind routing.MatchKind
		switch e.Kind {
		case "suffix":
			kind = routing.MatchSuffix
		case "exact":
			kind = routing.MatchExact
		default:
			return nil, fmt.Errorf("ai: unknown kind %q in %s", e.Kind, path)
		}
		rules = append(rules, routing.Rule{
			Set:    "ai",
			Kind:   kind,
			Value:  e.Value,
			Action: routing.ActionProxy,
		})
	}
	return rules, nil
}

type sampleJSON struct {
	Host   string `json:"host"`
	Action string `json:"action"`
	Set    string `json:"set"`
}

func (a *Adapter) ReadSamples(path string) ([]routing.Sample, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("samples: read %s: %w", path, err)
	}
	var raw []sampleJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("samples: parse %s: %w", path, err)
	}
	samples := make([]routing.Sample, 0, len(raw))
	for _, r := range raw {
		var action routing.Action
		switch r.Action {
		case "DIRECT":
			action = routing.ActionDirect
		case "PROXY":
			action = routing.ActionProxy
		case "REJECT":
			action = routing.ActionReject
		default:
			return nil, fmt.Errorf("samples: unknown action %q for host %s", r.Action, r.Host)
		}
		samples = append(samples, routing.Sample{
			Host:   r.Host,
			Action: action,
			Set:    r.Set,
		})
	}
	return samples, nil
}

func (a *Adapter) Write(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return fmt.Errorf("write %s: mkdir: %w", name, err)
	}
	if err := os.WriteFile(name, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

type manifestEntry struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

type manifestFile struct {
	Lock  string          `json:"lock"`
	Files []manifestEntry `json:"files"`
}

func (a *Adapter) WriteManifest(outDir string, lockPath string, files map[string][]byte) error {
	entries := make([]manifestEntry, 0, len(files))
	for name, data := range files {
		sum := sha256.Sum256(data)
		entries = append(entries, manifestEntry{
			File:   name,
			SHA256: hex.EncodeToString(sum[:]),
		})
	}
	mf := manifestFile{Lock: lockPath, Files: entries}
	data, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		return fmt.Errorf("manifest: marshal: %w", err)
	}
	data = append(data, '\n')
	dest := filepath.Join(outDir, "manifest.json")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("manifest: mkdir: %w", err)
	}
	return os.WriteFile(dest, data, 0o644)
}
