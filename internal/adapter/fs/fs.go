package fs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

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

type setEntry struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Added  string `json:"added"`
}

func (a *Adapter) ReadAI(path string) ([]routing.Rule, error) {
	return readSetJSON(path, "ai", routing.ActionProxy)
}

func (a *Adapter) ReadAIBlock(path string) ([]routing.Rule, error) {
	return readSetJSON(path, "ai-block", routing.ActionReject)
}

func (a *Adapter) ReadAIIP(path string) ([]routing.Rule, error) {
	return readSetJSON(path, "ai-ip", routing.ActionProxy)
}

func (a *Adapter) ReadWebRTC(path string) ([]routing.Rule, error) {
	return readSetJSON(path, "webrtc-guard", routing.ActionReject)
}

func (a *Adapter) ReadRejectExtra(path string) ([]routing.Rule, error) {
	return readSetJSON(path, "reject", routing.ActionReject)
}

func readSetJSON(path, setID string, action routing.Action) ([]routing.Rule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("set: read %s: %w", path, err)
	}
	var entries []setEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("set: parse %s: %w", path, err)
	}
	rules := make([]routing.Rule, 0, len(entries))
	for _, e := range entries {
		switch e.Kind {
		case "suffix":
			rules = append(rules, routing.Rule{
				Set:    setID,
				Kind:   routing.MatchSuffix,
				Value:  e.Value,
				Action: action,
			})
		case "exact":
			rules = append(rules, routing.Rule{
				Set:    setID,
				Kind:   routing.MatchExact,
				Value:  e.Value,
				Action: action,
			})
		case "keyword":
			rules = append(rules, routing.Rule{
				Set:    setID,
				Kind:   routing.MatchKeyword,
				Value:  e.Value,
				Action: action,
			})
		case "port":
			p, err := strconv.ParseUint(e.Value, 10, 16)
			if err != nil {
				return nil, fmt.Errorf("set: invalid port %q in %s: %w", e.Value, path, err)
			}
			rules = append(rules, routing.Rule{
				Set:    setID,
				Kind:   routing.MatchPort,
				Port:   uint16(p),
				Action: action,
			})
		case "cidr":
			pfx, err := netip.ParsePrefix(e.Value)
			if err != nil {
				return nil, fmt.Errorf("set: invalid cidr %q in %s: %w", e.Value, path, err)
			}
			rules = append(rules, routing.Rule{
				Set:    setID,
				Kind:   routing.MatchCIDR,
				CIDR:   pfx,
				Action: action,
			})
		default:
			return nil, fmt.Errorf("set: unknown kind %q in %s", e.Kind, path)
		}
	}
	return rules, nil
}

type sampleJSON struct {
	Host   string `json:"host"`
	IP     string `json:"ip"`
	Port   uint16 `json:"port"`
	Action string `json:"action"`
	Set    string `json:"set"`
	Note   string `json:"note"`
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
		var ip netip.Addr
		if r.IP != "" {
			parsed, err := netip.ParseAddr(r.IP)
			if err != nil {
				return nil, fmt.Errorf("samples: invalid ip %q: %w", r.IP, err)
			}
			ip = parsed
		}
		samples = append(samples, routing.Sample{
			Host:   r.Host,
			IP:     ip,
			Port:   r.Port,
			Action: action,
			Set:    r.Set,
			Note:   r.Note,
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

func (a *Adapter) SaveBackup(path string, state port.SystemState, force bool) error {
	if strings.TrimSpace(state.Timezone) == "" {
		return errors.New("backup: missing timezone")
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("backup: marshal: %w", err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("backup: mkdir: %w", err)
	}

	var f *os.File
	if force {
		f, err = os.CreateTemp(dir, ".posture-*")
	} else {
		f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		// Windows may expose a directory collision as EISDIR or access denied.
		if errors.Is(err, syscall.EISDIR) {
			return fmt.Errorf("%w: %w", os.ErrExist, err)
		}
		if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) {
			if info, statErr := os.Lstat(path); statErr == nil && info.IsDir() {
				return fmt.Errorf("%w: %w", os.ErrExist, err)
			}
		}
	}
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && force {
		err = replaceBackup(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	return syncBackupDir(dir)
}

func replaceBackup(temp, path string) error {
	old, err := openBackup(path)
	if err == nil {
		if err := old.Close(); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(temp, path)
}

func openBackup(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("backup: %s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err == nil && !os.SameFile(info, opened) {
		err = fmt.Errorf("backup: %s changed while opening", path)
	}
	if err == nil {
		err = checkBackupLinks(f, opened)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func (a *Adapter) LoadBackup(path string) (port.SystemState, error) {
	f, err := openBackup(path)
	if err != nil {
		return port.SystemState{}, fmt.Errorf("backup: read %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	if err != nil {
		return port.SystemState{}, fmt.Errorf("backup: read %s: %w", path, err)
	}
	var raw struct {
		Timezone         string `json:"timezone"`
		AutoTimezone     *bool  `json:"auto_timezone"`
		LocationServices *bool  `json:"location_services"`
		LocationKnown    *bool  `json:"location_known"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return port.SystemState{}, fmt.Errorf("backup: parse %s: %w", path, err)
	}
	if strings.TrimSpace(raw.Timezone) == "" || raw.AutoTimezone == nil || raw.LocationServices == nil || raw.LocationKnown == nil {
		return port.SystemState{}, fmt.Errorf("backup: parse %s: missing timezone or boolean field", path)
	}
	if !*raw.LocationKnown && *raw.LocationServices {
		return port.SystemState{}, fmt.Errorf("backup: parse %s: enabled location services require a known location state", path)
	}
	return port.SystemState{
		Timezone:         raw.Timezone,
		AutoTimezone:     *raw.AutoTimezone,
		LocationServices: *raw.LocationServices,
		LocationKnown:    *raw.LocationKnown,
	}, nil
}
