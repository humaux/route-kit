package claudeclean

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

type Scanner struct {
	Home              string
	ConfigDir         string
	RootSource        claudeclean.RootSource
	GOOS              string
	Data              Data
	Credentials       port.CredentialStore
	LegacyBackupRoots []string
}

const (
	configTemplate  = "~/.claude"
	jsonTemplate    = "~/.claude.json"
	jsonOldTemplate = "~/.claude/.claude.json"
	tokenUID          = "{uid}"
	tokenScratch      = "{scratch}"
	tokenAppData      = "{appdata}"
	tokenLocalAppData = "{localappdata}"
)

func (s *Scanner) Scan(ctx context.Context) (claudeclean.Inventory, error) {
	inv := claudeclean.Inventory{
		Root:     claudeclean.ConfigRoot{Path: s.template(s.configDir()), Source: s.rootSource()},
		Warnings: []string{},
	}
	if err := ctx.Err(); err != nil {
		return inv, err
	}
	for _, p := range s.Data.Protected {
		if p.Platform != "all" && p.Platform != s.GOOS {
			continue
		}
		inv.Protected = append(inv.Protected, s.template(s.expand(p.Path)))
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
	for _, target := range s.jsonTargets() {
		if err := s.collectUnknownKeys(target, &inv); err != nil {
			return inv, err
		}
	}
	if err := s.collectLegacyBackups(&inv); err != nil {
		return inv, err
	}
	inv.Warnings = append(inv.Warnings, s.settingsBackupWarnings()...)
	inv.Warnings = append(inv.Warnings, "If /heapdump was used, delete the <session-id>.heapsnapshot and <session-id>-diagnostics.json files yourself. They are written to ~/Desktop, or to the home directory on Linux without a Desktop folder. route-kit does not search for *.heapsnapshot, because other tools use the same extension. The snapshot can contain the conversation and credentials.")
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
	if kind == claudeclean.KindJSONKeep {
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
		if s.GOOS == "darwin" && s.alternateDir() {
			inv.Warnings = append(inv.Warnings, fmt.Sprintf("keychain entry %s: macOS may name it differently when CLAUDE_CONFIG_DIR is set, so the program leaves it alone; delete it by hand if it is still there", e.Path))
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
	case claudeclean.KindCredentialFile:
		abs := s.expandEntry(e)
		if _, err := os.Lstat(abs); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return fmt.Errorf("claudeclean: credential file %s: %w", e.Path, err)
		}
		inv.Entries = append(inv.Entries, claudeclean.Entry{
			Path:     e.Path,
			Resolved: abs,
			Level:    level,
			Kind:     kind,
		})
		return nil
	case claudeclean.KindJSONKeep:
		return nil
	case claudeclean.KindJSONField, claudeclean.KindJSONSubfield:
		return s.collectJSON(e, level, kind, inv)
	case claudeclean.KindFileGlob:
		pattern := s.expandEntry(e)
		if pattern == "" {
			inv.Warnings = append(inv.Warnings, e.Path+" left alone: the Windows application-data directory is not an absolute path")
			return nil
		}
		matches, err := filepath.Glob(pattern)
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
	abs := s.expandEntry(e)
	scratch := strings.Contains(e.Path, tokenScratch)
	if abs == "" {
		if scratch {
			inv.Warnings = append(inv.Warnings, "scratch directory left alone: no absolute temporary directory")
		} else {
			inv.Warnings = append(inv.Warnings, e.Path+" left alone: the Windows application-data directory is not an absolute path")
		}
		return nil
	}
	if scratch {
		abs = filepath.Clean(abs)
	}
	st, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		if scratch {
			inv.Warnings = append(inv.Warnings, fmt.Sprintf("scratch directory %s left alone: could not inspect it or verify its owner", s.template(abs)))
			return nil
		}
		return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
	}
	if scratch && !validScratchDir(abs, st) {
		inv.Warnings = append(inv.Warnings, fmt.Sprintf("scratch directory %s left alone: it is not a real directory with a verified current-user owner", s.template(abs)))
		return nil
	}
	total, cowork, err := sizeOf(abs, st)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", e.Path, err)
	}
	inv.Entries = append(inv.Entries, claudeclean.Entry{
		Path:        s.template(abs),
		Resolved:    abs,
		Level:       level,
		Kind:        kind,
		Bytes:       total,
		CoworkBytes: cowork,
		Scratch:     scratch,
	})
	return nil
}

func validScratchDir(path string, info os.FileInfo) bool {
	return info.Mode().Type() == os.ModeDir && scratchOwnedByCurrentUser(path, info)
}

func (s *Scanner) jsonTargets() []string {
	config := s.expand(jsonTemplate)
	old := s.expand(jsonOldTemplate)
	if filepath.Clean(config) == filepath.Clean(old) {
		return []string{config}
	}
	return []string{config, old}
}

func (s *Scanner) targetsFor(path string) []string {
	if path == jsonTemplate {
		return s.jsonTargets()
	}
	return []string{s.expand(path)}
}

func (s *Scanner) collectJSON(e PathEntry, level claudeclean.Level, kind claudeclean.Kind, inv *claudeclean.Inventory) error {
	for _, target := range s.targetsFor(e.Path) {
		var err error
		if kind == claudeclean.KindJSONSubfield {
			err = s.collectJSONSubfield(e, level, target, inv)
		} else {
			err = s.collectJSONField(e, level, target, inv)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Scanner) collectJSONField(e PathEntry, level claudeclean.Level, target string, inv *claudeclean.Inventory) error {
	present, err := jsonFieldPresent(target, e.Field)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("claudeclean: %s: %w", target, err)
	}
	if !present {
		return nil
	}
	inv.Entries = append(inv.Entries, claudeclean.Entry{
		Path:     s.template(target),
		Resolved: target,
		Level:    level,
		Kind:     claudeclean.KindJSONField,
		Field:    e.Field,
	})
	return nil
}

func (s *Scanner) collectJSONSubfield(e PathEntry, level claudeclean.Level, target string, inv *claudeclean.Inventory) error {
	stats, err := scanSubfields(target, e.Field, e.KeepSubfields, e.KnownSubfields)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("claudeclean: %s: %w", target, err)
	}
	if !stats.present || !stats.changed {
		return nil
	}
	inv.Entries = append(inv.Entries, claudeclean.Entry{
		Path:      s.template(target),
		Resolved:  target,
		Level:     level,
		Kind:      claudeclean.KindJSONSubfield,
		Field:     e.Field,
		Subfields: append([]string(nil), e.KeepSubfields...),
	})
	inv.JSONReports = append(inv.JSONReports, claudeclean.JSONReport{
		Path:    s.template(target),
		Field:   e.Field,
		Level:   level,
		Kept:    stats.kept,
		Removed: stats.removed,
		NewKeys: stats.newKeys,
	})
	return nil
}

func (s *Scanner) collectUnknownKeys(target string, inv *claudeclean.Inventory) error {
	raw, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("claudeclean: %s: %w", target, err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", target, err)
	}
	known := s.knownJSONKeys()
	if len(known) == 0 {
		return nil
	}
	var unknown []string
	for key := range obj {
		if _, ok := known[key]; ok {
			continue
		}
		unknown = append(unknown, key)
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		inv.Entries = append(inv.Entries, claudeclean.Entry{
			Path:     s.template(target),
			Resolved: target,
			Level:    claudeclean.LevelMedium,
			Kind:     claudeclean.KindJSONField,
			Field:    key,
		})
	}
	inv.JSONReports = append(inv.JSONReports, claudeclean.JSONReport{
		Path:    s.template(target),
		Level:   claudeclean.LevelMedium,
		NewKeys: unknown,
	})
	return nil
}

func (s *Scanner) collectLegacyBackups(inv *claudeclean.Inventory) error {
	var seen []os.FileInfo
	now := time.Now()
	for _, root := range s.LegacyBackupRoots {
		if root == "" {
			continue
		}
		root, err := filepath.Abs(root)
		if err != nil {
			return fmt.Errorf("claudeclean: resolve old backup root: %w", err)
		}
		st, err := os.Lstat(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("claudeclean: %s: %w", root, err)
		}
		if st.Mode().Type() != os.ModeDir {
			inv.Warnings = append(inv.Warnings, fmt.Sprintf("old backup root %s left alone: it is not a real directory", s.template(root)))
			continue
		}
		if slices.ContainsFunc(seen, func(prev os.FileInfo) bool { return os.SameFile(prev, st) }) {
			continue
		}
		seen = append(seen, st)
		entries, err := os.ReadDir(root)
		if err != nil {
			return fmt.Errorf("claudeclean: %s: %w", root, err)
		}
		for _, ent := range entries {
			stamp, validName := legacyBatchTime(ent.Name(), now)
			if !ent.IsDir() && ent.Type()&os.ModeSymlink == 0 && !validName {
				continue
			}
			dir := filepath.Join(root, ent.Name())
			if !validName || !ent.IsDir() || !isLegacyBackup(dir, stamp) {
				inv.Warnings = append(inv.Warnings, fmt.Sprintf("old backup candidate %s left alone: its name, manifest or contents do not prove it is a route-kit batch", s.template(dir)))
				continue
			}
			total, cowork, err := walkSize(dir)
			if err != nil {
				inv.Warnings = append(inv.Warnings, fmt.Sprintf("old backup candidate %s left alone: could not measure its contents", s.template(dir)))
				continue
			}
			inv.Entries = append(inv.Entries, claudeclean.Entry{
				Path:         s.template(dir),
				Resolved:     dir,
				Level:        claudeclean.LevelHigh,
				Kind:         claudeclean.KindDir,
				Bytes:        total,
				CoworkBytes:  cowork,
				LegacyBackup: true,
			})
		}
	}
	return nil
}

func (s *Scanner) knownJSONKeys() map[string]struct{} {
	out := make(map[string]struct{})
	for _, e := range s.Data.Paths {
		if e.Platform != "all" && e.Platform != s.GOOS {
			continue
		}
		if e.Path != jsonTemplate || e.Field == "" {
			continue
		}
		switch e.Kind {
		case "json-field", "json-subfield", "json-keep":
			out[e.Field] = struct{}{}
		}
	}
	return out
}

type subfieldScan struct {
	present bool
	kept    int
	removed int
	changed bool
	newKeys []string
}

func scanSubfields(path, field string, keep, known []string) (subfieldScan, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return subfieldScan{}, err
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return subfieldScan{}, err
	}
	parent, ok := obj[field]
	if !ok {
		return subfieldScan{}, nil
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(parent, &entries); err != nil {
		return subfieldScan{}, fmt.Errorf("%s is not a JSON object: %w", field, err)
	}
	keepSet := make(map[string]struct{}, len(keep))
	for _, k := range keep {
		keepSet[k] = struct{}{}
	}
	knownSet := make(map[string]struct{}, len(known))
	for _, k := range known {
		knownSet[k] = struct{}{}
	}
	out := subfieldScan{present: true}
	fresh := make(map[string]struct{})
	for _, entry := range entries {
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(entry, &sub); err != nil {
			out.removed++
			out.changed = true
			continue
		}
		survives := false
		for k, v := range sub {
			if _, ok := keepSet[k]; ok {
				if !emptyJSONValue(v) {
					survives = true
				}
				continue
			}
			out.changed = true
			if _, ok := knownSet[k]; !ok {
				fresh[k] = struct{}{}
			}
		}
		if survives {
			out.kept++
		} else {
			out.removed++
			out.changed = true
		}
	}
	for k := range fresh {
		out.newKeys = append(out.newKeys, k)
	}
	sort.Strings(out.newKeys)
	return out, nil
}

func (s *Scanner) browser(e PathEntry) (claudeclean.BrowserTarget, bool, error) {
	abs := s.expand(e.Path)
	if abs == "" {
		return claudeclean.BrowserTarget{}, false, nil
	}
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
	lower := strings.ToLower(filepath.ToSlash(dir))
	switch {
	case strings.Contains(lower, "google/chrome") || strings.Contains(lower, "google-chrome"):
		return "Chrome"
	case strings.Contains(lower, "microsoft edge") || strings.Contains(lower, "microsoft/edge") || strings.Contains(lower, "microsoft-edge"):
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
	dir := s.configDir()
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
		known[filepath.Clean(s.expand(prefix))] = struct{}{}
	}
	known[filepath.Clean(s.expand(jsonOldTemplate))] = struct{}{}
	guards := make([]string, 0, len(protected))
	for _, p := range protected {
		guards = append(guards, filepath.Clean(s.expand(p)))
	}
	var out []string
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), settingsBackupPrefix) {
			continue
		}
		full := filepath.Join(dir, ent.Name())
		if _, ok := known[full]; ok {
			continue
		}
		covered := false
		for _, p := range guards {
			if p == full || strings.HasPrefix(p, full+string(filepath.Separator)) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		out = append(out, s.template(full))
	}
	sort.Strings(out)
	return out
}

const settingsBackupPrefix = "settings.json.bak"

func (s *Scanner) settingsBackupWarnings() []string {
	matches, err := filepath.Glob(filepath.Join(s.configDir(), settingsBackupPrefix+"*"))
	if err != nil || len(matches) == 0 {
		return nil
	}
	sort.Strings(matches)
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, filepath.Base(m))
	}
	return []string{fmt.Sprintf("found %d settings backup file(s), left alone: %s (check them yourself; they can hold API keys)", len(names), strings.Join(names, ", "))}
}

func (s *Scanner) configDir() string {
	if s.ConfigDir != "" {
		return s.ConfigDir
	}
	return filepath.Join(s.Home, ".claude")
}

func (s *Scanner) rootSource() claudeclean.RootSource {
	switch s.RootSource {
	case claudeclean.RootDefault, claudeclean.RootEnvironment, claudeclean.RootFlag:
		return s.RootSource
	}
	return claudeclean.RootDefault
}

func (s *Scanner) alternateDir() bool {
	if s.ConfigDir == "" || s.Home == "" {
		return s.ConfigDir != ""
	}
	return filepath.Clean(s.ConfigDir) != filepath.Join(s.Home, ".claude")
}

func (s *Scanner) expand(path string) string {
	if path == configTemplate {
		return s.configDir()
	}
	if strings.HasPrefix(path, configTemplate+"/") {
		return s.resolveTokens(filepath.Join(s.configDir(), path[len(configTemplate)+1:]))
	}
	if path == jsonTemplate {
		if s.alternateDir() {
			return filepath.Join(s.configDir(), ".claude.json")
		}
		return filepath.Join(s.Home, ".claude.json")
	}
	if strings.HasPrefix(path, "~/") {
		return s.resolveTokens(filepath.Join(s.Home, path[2:]))
	}
	return s.resolveTokens(path)
}

func (s *Scanner) expandEntry(e PathEntry) string {
	if e.Root != "home" {
		return s.expand(e.Path)
	}
	path := e.Path
	if path == configTemplate {
		return filepath.Join(s.Home, ".claude")
	}
	if strings.HasPrefix(path, configTemplate+"/") {
		return s.resolveTokens(filepath.Join(s.Home, ".claude", path[len(configTemplate)+1:]))
	}
	if strings.HasPrefix(path, "~/") {
		return s.resolveTokens(filepath.Join(s.Home, path[2:]))
	}
	return s.resolveTokens(path)
}

func (s *Scanner) resolveTokens(path string) string {
	if !strings.Contains(path, "{") {
		return path
	}
	if strings.Contains(path, tokenScratch) {
		dir := s.scratchDir()
		if !filepath.IsAbs(dir) {
			return ""
		}
		path = strings.ReplaceAll(path, tokenScratch, dir)
	}
	if strings.Contains(path, tokenUID) {
		path = strings.ReplaceAll(path, tokenUID, strconv.Itoa(currentUID()))
	}
	if strings.Contains(path, tokenAppData) {
		dir := s.windowsKnownDir("APPDATA", "AppData", "Roaming")
		if dir == "" {
			return ""
		}
		path = strings.ReplaceAll(path, tokenAppData, dir)
	}
	if strings.Contains(path, tokenLocalAppData) {
		dir := s.windowsKnownDir("LOCALAPPDATA", "AppData", "Local")
		if dir == "" {
			return ""
		}
		path = strings.ReplaceAll(path, tokenLocalAppData, dir)
	}
	return filepath.FromSlash(path)
}

func (s *Scanner) windowsKnownDir(envName, parent, leaf string) string {
	if s.GOOS != "windows" {
		return ""
	}
	if value := os.Getenv(envName); filepath.IsAbs(value) {
		return value
	}
	if s.Home == "" {
		return ""
	}
	return filepath.Join(s.Home, parent, leaf)
}

func (s *Scanner) scratchDir() string {
	base := os.Getenv("CLAUDE_CODE_TMPDIR")
	switch s.GOOS {
	case "darwin":
		base = cmp.Or(base, "/private/tmp")
	case "linux":
		base = cmp.Or(base, os.Getenv("TMPDIR"), "/tmp")
	case "windows":
		// os.TempDir prefers TMP and can fall back to the user's home.
		base = cmp.Or(base, os.Getenv("TEMP"), os.Getenv("TMP"))
		if base == "" {
			return ""
		}
		return filepath.Join(base, "claude")
	default:
		return ""
	}
	return filepath.Join(base, "claude-"+strconv.Itoa(currentUID()))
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
