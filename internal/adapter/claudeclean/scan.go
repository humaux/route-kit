package claudeclean

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

type Scanner struct {
	Home        string
	GOOS        string
	Data        Data
	Credentials port.CredentialStore
}

func (s *Scanner) Scan(ctx context.Context) (claudeclean.Inventory, error) {
	var inv claudeclean.Inventory
	if err := ctx.Err(); err != nil {
		return inv, err
	}
	for _, p := range s.Data.Protected {
		if p.Platform != "all" && p.Platform != s.GOOS {
			continue
		}
		inv.Protected = append(inv.Protected, p.Path)
	}
	for _, d := range s.Data.Domains {
		inv.Domains = append(inv.Domains, d.Value)
	}

	for _, e := range s.Data.Paths {
		if e.Platform != "all" && e.Platform != s.GOOS {
			continue
		}
		if err := s.collect(ctx, e, &inv); err != nil {
			return inv, err
		}
	}

	inv.Unrecognized = s.unrecognized(inv.Protected)
	return inv, nil
}

func (s *Scanner) collect(ctx context.Context, e PathEntry, inv *claudeclean.Inventory) error {
	kind, err := claudeclean.ParseKind(e.Kind)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
	}
	if kind == claudeclean.KindBrowserProfile {
		target, ok, err := s.browser(e)
		if err != nil {
			return err
		}
		if ok {
			inv.Browsers = append(inv.Browsers, target)
		}
		return nil
	}
	level, err := claudeclean.ParseLevel(e.Layer)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
	}

	switch kind {
	case claudeclean.KindCredential:
		if s.Credentials == nil {
			return nil
		}
		exists, err := s.Credentials.Exists(ctx, e.Path)
		if err != nil {
			return fmt.Errorf("claudeclean: credential %s: %w", e.Path, err)
		}
		if !exists {
			return nil
		}
		inv.Entries = append(inv.Entries, claudeclean.Entry{
			Path:     e.Path,
			Resolved: e.Path,
			Level:    level,
			Kind:     kind,
		})
		return nil
	case claudeclean.KindJSONField:
		abs := s.expand(e.Path)
		present, err := jsonFieldPresent(abs, e.Field)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
		}
		if !present {
			return nil
		}
		inv.Entries = append(inv.Entries, claudeclean.Entry{
			Path:     e.Path,
			Resolved: abs,
			Level:    level,
			Kind:     kind,
			Field:    e.Field,
		})
		return nil
	case claudeclean.KindFileGlob:
		matches, err := filepath.Glob(s.expand(e.Path))
		if err != nil {
			return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
		}
		sort.Strings(matches)
		for _, m := range matches {
			total, cowork, err := walkSize(m)
			if err != nil {
				return fmt.Errorf("claudeclean: %s: %w", m, err)
			}
			inv.Entries = append(inv.Entries, claudeclean.Entry{
				Path:        s.template(m),
				Resolved:    m,
				Level:       level,
				Kind:        kind,
				Bytes:       total,
				CoworkBytes: cowork,
			})
		}
		return nil
	case claudeclean.KindDir, claudeclean.KindFile:
		return s.collectStat(e, level, kind, inv)
	case claudeclean.KindBrowserProfile:
		return fmt.Errorf("%w: %s", claudeclean.ErrBrowserIsGuidedOnly, e.Path)
	}
	return fmt.Errorf("claudeclean: %s has kind %s", e.Path, kind)
}

func (s *Scanner) collectStat(e PathEntry, level claudeclean.Level, kind claudeclean.Kind, inv *claudeclean.Inventory) error {
	abs := s.expand(e.Path)
	st, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
	}
	total, cowork, err := sizeOf(abs, st)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
	}
	inv.Entries = append(inv.Entries, claudeclean.Entry{
		Path:        e.Path,
		Resolved:    abs,
		Level:       level,
		Kind:        kind,
		Bytes:       total,
		CoworkBytes: cowork,
	})
	return nil
}

func (s *Scanner) browser(e PathEntry) (claudeclean.BrowserTarget, bool, error) {
	abs := s.expand(e.Path)
	st, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return claudeclean.BrowserTarget{}, false, nil
		}
		return claudeclean.BrowserTarget{}, false, fmt.Errorf("claudeclean: %s: %w", e.Path, err)
	}
	if !st.IsDir() {
		return claudeclean.BrowserTarget{}, false, nil
	}
	name := browserName(abs)
	return claudeclean.BrowserTarget{
		Browser:     name,
		DataPath:    e.Path,
		SettingsURL: e.SettingsURL,
		MenuPath:    e.MenuPath,
		Profiles:    browserProfiles(abs, name),
	}, true, nil
}

func browserName(dir string) string {
	lower := strings.ToLower(dir)
	switch {
	case strings.Contains(lower, "google/chrome"):
		return "Chrome"
	case strings.Contains(lower, "microsoft edge"):
		return "Edge"
	case strings.Contains(lower, "brave"):
		return "Brave"
	case strings.Contains(lower, "chromium"):
		return "Chromium"
	case strings.Contains(lower, "firefox"):
		return "Firefox"
	case strings.HasSuffix(lower, "/safari"):
		return "Safari"
	}
	return filepath.Base(dir)
}

func browserProfiles(dir, name string) []string {
	switch name {
	case "Firefox":
		return firefoxProfiles(dir)
	case "Safari":
		return []string{"Safari"}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		label := ent.Name()
		if label == "Default" || strings.HasPrefix(label, "Profile ") {
			out = append(out, label)
		}
	}
	sort.Strings(out)
	return out
}

func firefoxProfiles(dir string) []string {
	var out []string
	if entries, err := os.ReadDir(filepath.Join(dir, "Profiles")); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				out = append(out, ent.Name())
			}
		}
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if ent.IsDir() && strings.Contains(name, "default") && !strings.Contains(name, "Profiles") {
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (s *Scanner) unrecognized(protected []string) []string {
	dir := filepath.Join(s.Home, ".claude")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	known := make(map[string]struct{})
	for _, e := range s.Data.Paths {
		if e.Platform != "all" && e.Platform != s.GOOS {
			continue
		}
		if e.Kind == "credential" {
			continue
		}
		prefix := e.Path
		if idx := strings.Index(prefix, "*"); idx >= 0 {
			prefix = strings.TrimSuffix(prefix[:idx], "/")
		}
		known[prefix] = struct{}{}
	}
	var out []string
	for _, ent := range entries {
		path := "~/.claude/" + ent.Name()
		if _, ok := known[path]; ok {
			continue
		}
		covered := false
		for _, p := range protected {
			if strings.HasPrefix(p, path+"/") || p == path {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

func (s *Scanner) expand(path string) string {
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(s.Home, path[2:])
	}
	return path
}

func (s *Scanner) template(path string) string {
	if s.Home == "" {
		return path
	}
	clean := filepath.Clean(path)
	if clean == s.Home {
		return "~"
	}
	if strings.HasPrefix(clean, s.Home+string(filepath.Separator)) {
		return "~/" + filepath.ToSlash(clean[len(s.Home)+1:])
	}
	return path
}

func jsonFieldPresent(path, field string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false, err
	}
	_, ok := obj[field]
	return ok, nil
}

func sizeOf(path string, st os.FileInfo) (int64, int64, error) {
	if !st.IsDir() {
		return st.Size(), 0, nil
	}
	return walkSize(path)
}

func walkSize(root string) (int64, int64, error) {
	var total, cowork int64
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		total += info.Size()
		if isCoworkPath(root, path) {
			cowork += info.Size()
		}
		return nil
	})
	return total, cowork, err
}

func isCoworkPath(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		lower := strings.ToLower(part)
		if lower == "scratch-workspaces" || strings.Contains(lower, "cowork") {
			return true
		}
	}
	return false
}
