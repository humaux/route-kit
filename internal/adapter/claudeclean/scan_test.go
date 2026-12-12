package claudeclean

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
)

type fakeCredentials struct {
	present map[string]bool
	err     error
}

func (f fakeCredentials) Exists(ctx context.Context, service string) (bool, error) {
	return f.present[service], f.err
}

func (f fakeCredentials) Delete(ctx context.Context, service string) error { return nil }

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScanCollectsLayers(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude/cache/blob"), 10)
	writeFile(t, filepath.Join(home, ".claude/history.jsonl"), 20)
	writeFile(t, filepath.Join(home, ".claude/projects/p1/a.jsonl"), 30)
	writeFile(t, filepath.Join(home, ".claude/projects/p1/memory/note.md"), 40)
	writeFile(t, filepath.Join(home, ".claude/skills/s/SKILL.md"), 50)
	writeFile(t, filepath.Join(home, ".claude.json"), 60)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"userID":"u"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/cache"},
			{Platform: "all", Layer: "medium", Kind: "file", Path: "~/.claude/history.jsonl"},
			{Platform: "all", Layer: "medium", Kind: "file-glob", Path: "~/.claude/projects/*/*.jsonl"},
			{Platform: "all", Layer: "high", Kind: "json-field", Path: "~/.claude.json", Field: "userID"},
			{Platform: "all", Layer: "high", Kind: "json-field", Path: "~/.claude.json", Field: "machineID"},
			{Platform: "all", Layer: "high", Kind: "credential", Path: "Claude Code-credentials"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}, {Platform: "all", Kind: "dir", Path: "~/.claude/projects/*/memory"}},
		Domains:   []DomainEntry{{Value: "claude.ai"}},
	}
	scanner := &Scanner{
		Home:        home,
		GOOS:        "darwin",
		Data:        data,
		Credentials: fakeCredentials{present: map[string]bool{"Claude Code-credentials": true}},
	}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(inv.Protected, []string{"~/.claude/skills", "~/.claude/projects/*/memory"}) {
		t.Fatalf("protected = %v", inv.Protected)
	}
	if !reflect.DeepEqual(inv.Domains, []string{"claude.ai"}) {
		t.Fatalf("domains = %v", inv.Domains)
	}

	want := map[string]int64{
		"~/.claude/cache":               10,
		"~/.claude/history.jsonl":       20,
		"~/.claude/projects/p1/a.jsonl": 30,
		"~/.claude.json":                0,
		"Claude Code-credentials":       0,
	}
	got := make(map[string]int64, len(inv.Entries))
	for _, e := range inv.Entries {
		got[e.Path] = e.Bytes
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	for _, e := range inv.Entries {
		if e.Path == "~/.claude.json" && e.Field != "userID" {
			t.Fatalf("absent json field must not be collected, got %q", e.Field)
		}
		if e.Path == "Claude Code-credentials" && e.Resolved != "Claude Code-credentials" {
			t.Fatalf("credential resolved = %q", e.Resolved)
		}
	}

	if len(inv.Unrecognized) != 0 {
		t.Fatalf("unrecognized = %v, want none (memory and skills are protected)", inv.Unrecognized)
	}

	plan, err := claudeclean.NewPlan(inv, claudeclean.LevelAll)
	if err != nil {
		t.Fatalf("plan refused a protected-safe inventory: %v", err)
	}
	if plan.CoworkBytes != 0 {
		t.Fatalf("cowork bytes = %d", plan.CoworkBytes)
	}
}

func TestScanReportsUnrecognizedAndCowork(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude/telemetry/x"), 5)
	writeFile(t, filepath.Join(home, ".claude/unknown-thing/y"), 6)
	desktop := filepath.Join(home, "Library/Application Support/Claude")
	writeFile(t, filepath.Join(desktop, "logs/a.log"), 7)
	writeFile(t, filepath.Join(desktop, "scratch-workspaces/s/vm.img"), 100)
	writeFile(t, filepath.Join(desktop, "cowork-sessions/c/state"), 200)

	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/telemetry"},
			{Platform: "darwin", Layer: "high", Kind: "dir", Path: "~/Library/Application Support/Claude"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, GOOS: "darwin", Data: data}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(inv.Unrecognized, []string{"~/.claude/unknown-thing"}) {
		t.Fatalf("unrecognized = %v", inv.Unrecognized)
	}
	var desktopEntry claudeclean.Entry
	for _, e := range inv.Entries {
		if e.Path == "~/Library/Application Support/Claude" {
			desktopEntry = e
		}
	}
	if desktopEntry.Bytes != 307 {
		t.Fatalf("desktop bytes = %d, want 307", desktopEntry.Bytes)
	}
	if desktopEntry.CoworkBytes != 300 {
		t.Fatalf("cowork bytes = %d, want 300", desktopEntry.CoworkBytes)
	}
	plan, err := claudeclean.NewPlan(inv, claudeclean.LevelHigh)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if plan.CoworkBytes != 300 {
		t.Fatalf("cowork bytes = %d, want 300", plan.CoworkBytes)
	}
}

func TestScanBrowsers(t *testing.T) {
	home := t.TempDir()
	chrome := filepath.Join(home, "Library/Application Support/Google/Chrome")
	for _, profile := range []string{"Default", "Profile 1"} {
		if err := os.MkdirAll(filepath.Join(chrome, profile), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	edge := filepath.Join(home, "Library/Application Support/Microsoft Edge")
	if err := os.MkdirAll(edge, 0o700); err != nil {
		t.Fatal(err)
	}
	firefox := filepath.Join(home, "Library/Application Support/Firefox")
	if err := os.MkdirAll(filepath.Join(firefox, "Profiles", "abc.default-release"), 0o700); err != nil {
		t.Fatal(err)
	}
	safari := filepath.Join(home, "Library/Safari")
	if err := os.MkdirAll(safari, 0o700); err != nil {
		t.Fatal(err)
	}

	data := Data{
		Paths: []PathEntry{
			{Platform: "darwin", Layer: "browser", Kind: "browser-profile", Path: "~/Library/Application Support/Google/Chrome"},
			{Platform: "darwin", Layer: "browser", Kind: "browser-profile", Path: "~/Library/Application Support/Microsoft Edge"},
			{Platform: "darwin", Layer: "browser", Kind: "browser-profile", Path: "~/Library/Application Support/Firefox"},
			{Platform: "darwin", Layer: "browser", Kind: "browser-profile", Path: "~/Library/Safari"},
			{Platform: "all", Layer: "browser", Kind: "browser-profile", Path: "~/absent"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
		Domains:   []DomainEntry{{Value: "claude.ai"}},
	}
	scanner := &Scanner{Home: home, GOOS: "darwin", Data: data}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 0 {
		t.Fatalf("browser entries must not become cleanup entries: %v", inv.Entries)
	}
	want := map[string][]string{
		"Chrome":  {"Default", "Profile 1"},
		"Edge":    nil,
		"Firefox": {"abc.default-release"},
		"Safari":  {"Safari"},
	}
	got := make(map[string][]string, len(inv.Browsers))
	for _, b := range inv.Browsers {
		got[b.Browser] = b.Profiles
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("browsers = %v, want %v", got, want)
	}
	plan, err := claudeclean.NewPlan(inv, claudeclean.LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(plan.Steps) != 0 {
		t.Fatalf("steps = %d, want 0", len(plan.Steps))
	}
	if len(plan.Guided) != 4 {
		t.Fatalf("guided = %d, want 4 (Chrome 2 + Firefox 1 + Safari 1)", len(plan.Guided))
	}
}

func TestScanPlatformFilter(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude/cache/a"), 1)
	writeFile(t, filepath.Join(home, "Library/Logs/Claude/a"), 1)
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/cache"},
			{Platform: "darwin", Layer: "low", Kind: "dir", Path: "~/Library/Logs/Claude"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, GOOS: "linux", Data: data}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 || inv.Entries[0].Path != "~/.claude/cache" {
		t.Fatalf("linux must only see the all-platform entries, got %v", inv.Entries)
	}
}

func TestClaudeProcesses(t *testing.T) {
	candidates := []string{
		"/Applications/Claude.app/Contents/MacOS/Claude",
		"/usr/local/bin/claude",
		"Claude Helper (GPU)",
		"/usr/bin/login",
		"node",
		"/Applications/Claude.app/Contents/MacOS/Claude",
	}
	got := ClaudeProcesses(candidates)
	want := []string{
		"/Applications/Claude.app/Contents/MacOS/Claude",
		"/usr/local/bin/claude",
		"Claude Helper (GPU)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ClaudeProcesses = %v, want %v", got, want)
	}
	if len(ClaudeProcesses([]string{"node", "python3"})) != 0 {
		t.Fatalf("unrelated processes must not match")
	}
}

func TestTasklistCandidates(t *testing.T) {
	out := "\"Claude.exe\",\"4242\",\"Console\",\"1\",\"120,000 K\"\r\n\"node.exe\",\"1\",\"Console\",\"1\",\"1 K\"\r\n"
	got := ClaudeProcesses(TasklistCandidates(out))
	if !reflect.DeepEqual(got, []string{"Claude.exe"}) {
		t.Fatalf("tasklist match = %v", got)
	}
}

func TestScanFollowsConfigDir(t *testing.T) {
	home := t.TempDir()
	defaultDir := filepath.Join(home, ".claude")
	altDir := filepath.Join(home, ".claude-alt")
	writeFile(t, filepath.Join(defaultDir, "cache/blob"), 10)
	writeFile(t, filepath.Join(defaultDir, "history.jsonl"), 20)
	writeFile(t, filepath.Join(altDir, "cache/blob"), 11)
	writeFile(t, filepath.Join(altDir, "transcripts/old.txt"), 12)
	writeFile(t, filepath.Join(altDir, "skills/demo/SKILL.md"), 13)

	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/cache"},
			{Platform: "all", Layer: "medium", Kind: "file", Path: "~/.claude/history.jsonl"},
			{Platform: "all", Layer: "high", Kind: "credential", Path: "Claude Code-credentials"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
		Domains:   []DomainEntry{{Value: "claude.ai"}},
	}
	scanner := &Scanner{
		Home:        home,
		ConfigDir:   altDir,
		RootSource:  claudeclean.RootFlag,
		GOOS:        "darwin",
		Data:        data,
		Credentials: fakeCredentials{present: map[string]bool{"Claude Code-credentials": true}},
	}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if inv.Root != (claudeclean.ConfigRoot{Path: "~/.claude-alt", Source: claudeclean.RootFlag}) {
		t.Fatalf("root = %+v", inv.Root)
	}
	if !reflect.DeepEqual(inv.Protected, []string{"~/.claude-alt/skills"}) {
		t.Fatalf("protected = %v", inv.Protected)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %v, want only the entry inside the requested config dir", inv.Entries)
	}
	entry := inv.Entries[0]
	if entry.Path != "~/.claude-alt/cache" {
		t.Fatalf("path = %q, want ~/.claude-alt/cache", entry.Path)
	}
	if entry.Resolved != filepath.Join(altDir, "cache") {
		t.Fatalf("resolved = %q", entry.Resolved)
	}
	if !reflect.DeepEqual(inv.Unrecognized, []string{"~/.claude-alt/transcripts"}) {
		t.Fatalf("unrecognized = %v", inv.Unrecognized)
	}
	if len(inv.Entries) == 1 && inv.Entries[0].Path == "~/.claude/cache" {
		t.Fatalf("the default config dir must not be scanned")
	}
	if len(inv.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one note about the keychain entry", inv.Warnings)
	}
}

func TestScanDefaultRootKeepsTemplates(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", "cache/blob"), 10)
	scanner := &Scanner{
		Home: home,
		GOOS: "darwin",
		Data: Data{Paths: []PathEntry{{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/cache"}}},
	}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if inv.Root != (claudeclean.ConfigRoot{Path: "~/.claude", Source: claudeclean.RootDefault}) {
		t.Fatalf("root = %+v", inv.Root)
	}
	if len(inv.Entries) != 1 || inv.Entries[0].Path != "~/.claude/cache" {
		t.Fatalf("entries = %v", inv.Entries)
	}
	if len(inv.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none", inv.Warnings)
	}
}

func TestScanMovesClaudeJSONWithConfigDir(t *testing.T) {
	home := t.TempDir()
	altDir := filepath.Join(home, ".claude-alt")
	writeFile(t, filepath.Join(home, ".claude.json"), 10)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"userID":"default-user"}`), 0o600); err != nil {
		t.Fatalf("write home json: %v", err)
	}
	writeFile(t, filepath.Join(altDir, ".claude.json"), 10)
	if err := os.WriteFile(filepath.Join(altDir, ".claude.json"), []byte(`{"userID":"alt-user"}`), 0o600); err != nil {
		t.Fatalf("write alt json: %v", err)
	}

	scanner := &Scanner{
		Home:       home,
		ConfigDir:  altDir,
		RootSource: claudeclean.RootFlag,
		GOOS:       "linux",
		Data: Data{Paths: []PathEntry{
			{Platform: "all", Layer: "high", Kind: "json-field", Path: "~/.claude.json", Field: "userID"},
		}},
	}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %v, want the .claude.json inside the requested config dir", inv.Entries)
	}
	entry := inv.Entries[0]
	if entry.Resolved != filepath.Join(altDir, ".claude.json") {
		t.Fatalf("resolved = %q, want the file inside the config dir", entry.Resolved)
	}
	if entry.Path != "~/.claude-alt/.claude.json" {
		t.Fatalf("path = %q", entry.Path)
	}
	if len(inv.Unrecognized) != 0 {
		t.Fatalf("unrecognized = %v, want none: .claude.json is a known entry", inv.Unrecognized)
	}
}

func TestScanDefaultRootKeepsClaudeJSONInHome(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude.json"), 10)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"userID":"default-user"}`), 0o600); err != nil {
		t.Fatalf("write json: %v", err)
	}
	scanner := &Scanner{
		Home: home,
		GOOS: "linux",
		Data: Data{Paths: []PathEntry{
			{Platform: "all", Layer: "high", Kind: "json-field", Path: "~/.claude.json", Field: "userID"},
		}},
	}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %v", inv.Entries)
	}
	if inv.Entries[0].Resolved != filepath.Join(home, ".claude.json") || inv.Entries[0].Path != "~/.claude.json" {
		t.Fatalf("entry = %+v, want the home-level file with its template path", inv.Entries[0])
	}
}

func TestScanWarnsAboutSettingsBackups(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", "settings.json"), 10)
	writeFile(t, filepath.Join(home, ".claude", "settings.json.bak"), 10)
	writeFile(t, filepath.Join(home, ".claude", "settings.json.bak.2"), 10)
	scanner := &Scanner{Home: home, GOOS: "linux", Data: Data{Paths: []PathEntry{{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/cache"}}}}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one about the settings backups", inv.Warnings)
	}
	warning := inv.Warnings[0]
	if !strings.Contains(warning, "2 settings backup file(s)") {
		t.Fatalf("warning does not count the files: %q", warning)
	}
	for _, name := range []string{"settings.json.bak", "settings.json.bak.2"} {
		if !strings.Contains(warning, name) {
			t.Fatalf("warning does not name %s: %q", name, warning)
		}
	}
	for _, path := range inv.Unrecognized {
		if strings.HasPrefix(path, "~/.claude/settings.json.bak") {
			t.Fatalf("a settings backup is listed as unrecognized: %s", path)
		}
	}
}

func TestScanCredentialFile(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", ".credentials.json"), 42)
	scanner := &Scanner{
		Home: home,
		GOOS: "linux",
		Data: Data{
			Paths: []PathEntry{{Platform: "linux", Layer: "high", Kind: "credential-file", Path: "~/.claude/.credentials.json"}},
		},
	}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %v, want the credential file", inv.Entries)
	}
	entry := inv.Entries[0]
	if entry.Kind != claudeclean.KindCredentialFile || entry.Path != "~/.claude/.credentials.json" {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.Resolved != filepath.Join(home, ".claude", ".credentials.json") {
		t.Fatalf("resolved = %q", entry.Resolved)
	}
	if len(inv.Unrecognized) != 0 {
		t.Fatalf("unrecognized = %v, the credential file must not be listed as unrecognized", inv.Unrecognized)
	}
}

func TestScanSkipsAbsentCredentialFile(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	scanner := &Scanner{
		Home: home,
		GOOS: "windows",
		Data: Data{
			Paths: []PathEntry{{Platform: "windows", Layer: "high", Kind: "credential-file", Path: "~/.claude/.credentials.json"}},
		},
	}
	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 0 {
		t.Fatalf("entries = %v, want none", inv.Entries)
	}
}

func writeJSON(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func projectData(keep, known []string) Data {
	return Data{
		Paths: []PathEntry{{
			Platform:       "all",
			Layer:          "medium",
			Kind:           "json-subfield",
			Path:           "~/.claude.json",
			Field:          "projects",
			KeepSubfields:  keep,
			KnownSubfields: known,
		}},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
}

func TestScanPrunesProjectSubkeys(t *testing.T) {
	home := t.TempDir()
	writeJSON(t, filepath.Join(home, ".claude.json"), `{
  "projects": {
    "/work/a": {"mcpServers": {"demo": {"command": "demo"}}, "allowedTools": ["Bash"], "lastCost": 12, "brandNewSubkey": 1},
    "/work/b": {"lastCost": 3},
    "/work/c": {"mcpContextUris": []}
  }
}
`)
	keep := []string{"mcpServers", "enabledMcpServers", "disabledMcpServers", "enabledMcpjsonServers", "disabledMcpjsonServers", "mcpContextUris"}
	scanner := &Scanner{Home: home, GOOS: "linux", Data: projectData(keep, append(keep, "allowedTools", "lastCost"))}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %+v, want one subfield step", inv.Entries)
	}
	entry := inv.Entries[0]
	if entry.Kind != claudeclean.KindJSONSubfield || entry.Field != "projects" || entry.Level != claudeclean.LevelMedium {
		t.Fatalf("entry = %+v", entry)
	}
	if !reflect.DeepEqual(entry.Subfields, keep) {
		t.Fatalf("subfields = %v", entry.Subfields)
	}
	if len(inv.JSONReports) != 1 {
		t.Fatalf("reports = %+v", inv.JSONReports)
	}
	report := inv.JSONReports[0]
	if report.Path != "~/.claude.json" || report.Field != "projects" {
		t.Fatalf("report = %+v", report)
	}
	if report.Kept != 1 || report.Removed != 2 {
		t.Fatalf("kept = %d, removed = %d, want 1 and 2", report.Kept, report.Removed)
	}
	if want := []string{"brandNewSubkey"}; !reflect.DeepEqual(report.NewKeys, want) {
		t.Fatalf("new keys = %v, want %v", report.NewKeys, want)
	}
	if len(inv.Unrecognized) != 0 {
		t.Fatalf("unrecognized = %v", inv.Unrecognized)
	}
}

func TestScanSkipsProjectsThatNeedNoChange(t *testing.T) {
	home := t.TempDir()
	writeJSON(t, filepath.Join(home, ".claude.json"), `{"projects": {"/work/a": {"mcpServers": {"demo": {"command": "demo"}}}}}`)
	keep := []string{"mcpServers", "mcpContextUris"}
	scanner := &Scanner{Home: home, GOOS: "linux", Data: projectData(keep, keep)}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 0 || len(inv.JSONReports) != 0 {
		t.Fatalf("entries = %+v, reports = %+v, want nothing to do", inv.Entries, inv.JSONReports)
	}
}

func TestScanRemovesUnknownTopLevelKeys(t *testing.T) {
	home := t.TempDir()
	writeJSON(t, filepath.Join(home, ".claude.json"), `{"mcpServers": {"demo": {"command": "demo"}}, "theme": "dark", "brandNewKey": 1}`)
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "keep", Kind: "json-keep", Path: "~/.claude.json", Field: "mcpServers"},
			{Platform: "all", Layer: "medium", Kind: "json-field", Path: "~/.claude.json", Field: "theme"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, GOOS: "linux", Data: data}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 2 {
		t.Fatalf("entries = %+v, want theme and the unknown key", inv.Entries)
	}
	var fields []string
	for _, e := range inv.Entries {
		fields = append(fields, e.Field)
	}
	if want := []string{"theme", "brandNewKey"}; !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %v, want %v", fields, want)
	}
	for _, e := range inv.Entries {
		if e.Level != claudeclean.LevelMedium || e.Kind != claudeclean.KindJSONField {
			t.Fatalf("entry = %+v, want a medium json-field", e)
		}
	}
	if len(inv.JSONReports) != 1 {
		t.Fatalf("reports = %+v", inv.JSONReports)
	}
	if want := []string{"brandNewKey"}; !reflect.DeepEqual(inv.JSONReports[0].NewKeys, want) {
		t.Fatalf("new keys = %v, want %v", inv.JSONReports[0].NewKeys, want)
	}
}

func TestScanCoversTheLegacyClaudeJSON(t *testing.T) {
	home := t.TempDir()
	writeJSON(t, filepath.Join(home, ".claude.json"), `{"theme": "dark"}`)
	writeJSON(t, filepath.Join(home, ".claude", ".claude.json"), `{"theme": "light"}`)
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "medium", Kind: "json-field", Path: "~/.claude.json", Field: "theme"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, GOOS: "linux", Data: data}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	var paths []string
	for _, e := range inv.Entries {
		paths = append(paths, e.Path)
		if e.Resolved == "" {
			t.Fatalf("entry has no resolved path: %+v", e)
		}
	}
	if want := []string{"~/.claude.json", "~/.claude/.claude.json"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	if len(inv.Unrecognized) != 0 {
		t.Fatalf("unrecognized = %v, the legacy file is a known entry", inv.Unrecognized)
	}
}

func TestScanListsTheLegacyFileOnceUnderAnAlternateRoot(t *testing.T) {
	home := t.TempDir()
	alt := filepath.Join(home, ".claude-alt")
	writeJSON(t, filepath.Join(alt, ".claude.json"), `{"theme": "dark"}`)
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "medium", Kind: "json-field", Path: "~/.claude.json", Field: "theme"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, ConfigDir: alt, RootSource: claudeclean.RootFlag, GOOS: "linux", Data: data}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %+v, want the config file listed once", inv.Entries)
	}
	if inv.Entries[0].Resolved != filepath.Join(alt, ".claude.json") {
		t.Fatalf("resolved = %q", inv.Entries[0].Resolved)
	}
}

func TestScanCollectsTheWholeProjectsDir(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude/projects/demo/session/subagents/agent.jsonl"), 10)
	writeFile(t, filepath.Join(home, ".claude/projects/demo/session/tool-results/out.txt"), 10)
	writeFile(t, filepath.Join(home, ".claude/agent-memory/agent.md"), 10)
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "medium", Kind: "dir", Path: "~/.claude/projects"},
			{Platform: "all", Layer: "medium", Kind: "dir", Path: "~/.claude/agent-memory"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, GOOS: "linux", Data: data}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	var paths []string
	for _, e := range inv.Entries {
		paths = append(paths, e.Path)
	}
	want := []string{"~/.claude/projects", "~/.claude/agent-memory"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	if len(inv.Unrecognized) != 0 {
		t.Fatalf("unrecognized = %v", inv.Unrecognized)
	}
}

func TestScanExpandsTheScratchToken(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("CLAUDE_CODE_TMPDIR", tmp)
	home := t.TempDir()
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "medium", Kind: "dir", Path: "{scratch}"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, GOOS: runtime.GOOS, Data: data}
	scratch := filepath.Join(tmp, "claude-"+strconv.Itoa(os.Getuid()))
	if runtime.GOOS == "windows" {
		scratch = filepath.Join(tmp, "claude")
	}
	writeFile(t, filepath.Join(scratch, "session", "image.png"), 10)
	ensureScratchFixtureOwner(t, scratch)

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %+v, want the scratchpad dir", inv.Entries)
	}
	if inv.Entries[0].Resolved != scratch {
		t.Fatalf("resolved = %q, want %q", inv.Entries[0].Resolved, scratch)
	}
	if inv.Entries[0].Level != claudeclean.LevelMedium || inv.Entries[0].Bytes != 10 {
		t.Fatalf("scratch entry = %+v, want medium and 10 bytes", inv.Entries[0])
	}
}

func TestScratchPaths(t *testing.T) {
	// Compare paths only. No test may create or remove the system scratch directory.
	override, tmpdir, temp, tmp := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	leaf := "claude-" + strconv.Itoa(currentUID())
	check := func(platform, want string) {
		t.Helper()
		scanner := Scanner{GOOS: platform}
		if got := scanner.scratchDir(); got != want {
			t.Errorf("%s scratch: got %q, want %q", platform, got, want)
		}
	}
	t.Setenv("CLAUDE_CODE_TMPDIR", override)
	t.Setenv("TMPDIR", tmpdir)
	t.Setenv("TEMP", temp)
	t.Setenv("TMP", tmp)
	check("darwin", filepath.Join(override, leaf))
	check("linux", filepath.Join(override, leaf))
	check("windows", filepath.Join(override, "claude"))

	t.Setenv("CLAUDE_CODE_TMPDIR", "")
	check("darwin", filepath.Join("/private/tmp", leaf))
	check("linux", filepath.Join(tmpdir, leaf))
	check("windows", filepath.Join(temp, "claude"))

	t.Setenv("TMPDIR", "")
	check("darwin", filepath.Join("/private/tmp", leaf))
	check("linux", filepath.Join("/tmp", leaf))
	check("windows", filepath.Join(temp, "claude"))
	t.Setenv("TEMP", "")
	check("windows", filepath.Join(tmp, "claude"))
	t.Setenv("TMP", "")
	check("windows", "")
}

func TestScanSkipsRelativeScratchRoot(t *testing.T) {
	home := t.TempDir()
	t.Chdir(home)
	t.Setenv("CLAUDE_CODE_TMPDIR", "unrelated")
	leaf := "claude-" + strconv.Itoa(currentUID())
	if runtime.GOOS == "windows" {
		leaf = "claude"
	}
	dir := filepath.Join(home, "unrelated", leaf)
	writeFile(t, filepath.Join(dir, "keep"), 4)
	ensureScratchFixtureOwner(t, dir)
	scanner := Scanner{Home: home, GOOS: runtime.GOOS, Data: Data{
		Paths: []PathEntry{{Platform: "all", Layer: "medium", Kind: "dir", Path: "{scratch}"}},
	}}
	inv, err := scanner.Scan(t.Context())
	if err != nil || len(inv.Entries) != 0 || len(inv.Warnings) == 0 {
		t.Fatalf("relative scratch root should be skipped with a warning: %+v, %v", inv, err)
	}
}

func TestScanRejectsScratchFileAndSymlink(t *testing.T) {
	for _, link := range []bool{false, true} {
		name := "file"
		if link {
			name = "symlink"
		}
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("CLAUDE_CODE_TMPDIR", tmp)
			scratch := filepath.Join(tmp, "claude-"+strconv.Itoa(os.Getuid()))
			if runtime.GOOS == "windows" {
				scratch = filepath.Join(tmp, "claude")
			}
			if link {
				symlinkFixture(t, t.TempDir(), scratch)
			} else {
				writeFile(t, scratch, 4)
			}
			scanner := &Scanner{Home: t.TempDir(), GOOS: runtime.GOOS, Data: Data{
				Paths: []PathEntry{{Platform: "all", Layer: "medium", Kind: "dir", Path: "{scratch}"}},
			}}
			inv, err := scanner.Scan(context.Background())
			if err != nil || len(inv.Entries) != 0 || len(inv.Warnings) == 0 {
				t.Fatalf("unsafe scratch %s should be skipped with a warning: %+v, %v", name, inv, err)
			}
		})
	}
}

func symlinkFixture(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" && (os.IsPermission(err) || strings.Contains(err.Error(), "privilege is not held")) {
			t.Skipf("fixture symlink unavailable: %v", err)
		}
		t.Fatal(err)
	}
}

func TestScanKeepsChildLogsUnderHomeWhenConfigDirChanges(t *testing.T) {
	home := t.TempDir()
	alt := filepath.Join(home, ".claude-alt")
	writeFile(t, filepath.Join(home, ".claude/child-logs/session.log"), 10)
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/child-logs", Root: "home"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, ConfigDir: alt, RootSource: claudeclean.RootFlag, GOOS: "linux", Data: data}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(inv.Entries) != 1 {
		t.Fatalf("entries = %+v, want child-logs under home", inv.Entries)
	}
	want := filepath.Join(home, ".claude", "child-logs")
	if inv.Entries[0].Resolved != want {
		t.Fatalf("resolved = %q, want %q (child-logs stays under ~/.claude even with --config-dir)", inv.Entries[0].Resolved, want)
	}
}

func TestScanCollectsLegacyBackupBatches(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "route-kit-backups")
	const stamp = "20261211T194812Z"
	batch := filepath.Join(root, stamp)
	manifest := legacyManifestFixture(t, batch)
	writeJSON(t, filepath.Join(batch, "manifest.json"), manifest)
	writeFile(t, filepath.Join(batch, "0001-.claude.json"), 20)
	empty := `{"created_at":"2026-12-11T19:48:12.123Z","retain_days":0,"process_check":"","items":null}`
	for _, suffix := range []string{".1", ".99"} {
		writeJSON(t, filepath.Join(root, stamp+suffix, "manifest.json"), empty)
	}
	writeFile(t, filepath.Join(root, "not-a-batch"), 10)
	data := Data{
		Paths: []PathEntry{
			{Platform: "all", Layer: "low", Kind: "dir", Path: "~/.claude/cache"},
		},
		Protected: []ProtectedEntry{{Platform: "all", Kind: "dir", Path: "~/.claude/skills"}},
	}
	scanner := &Scanner{Home: home, GOOS: "linux", Data: data, LegacyBackupRoots: []string{root}}

	inv, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := map[string]int64{batch: int64(len(manifest) + 20)}
	for _, suffix := range []string{".1", ".99"} {
		want[filepath.Join(root, stamp+suffix)] = int64(len(empty))
	}
	for _, e := range inv.Entries {
		bytes, ok := want[e.Resolved]
		if !ok || !e.LegacyBackup || e.Level != claudeclean.LevelHigh || e.Bytes != bytes {
			t.Errorf("unexpected legacy backup entry: %+v", e)
		}
		delete(want, e.Resolved)
	}
	if len(want) != 0 {
		t.Fatalf("missing legacy backup entries: %v", want)
	}
}

func legacyManifestFixture(t *testing.T, batch string) string {
	t.Helper()
	resolved, err := json.Marshal(filepath.Join(filepath.Dir(batch), "fixture", ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	backup, err := json.Marshal(filepath.Join(batch, "0001-.claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"created_at":"2026-12-11T19:48:12.123Z","retain_days":7,"process_check":"ps","items":[{"action":"remove-json-field","path":"~/.claude.json","resolved":%s,"backup":%s,"field":"userID","bytes":0}]}`, resolved, backup)
}

func writeLegacyMoveBatch(t *testing.T, root string) (file, dir string) {
	t.Helper()
	batch := filepath.Join(root, "20200102T030405Z")
	writeJSON(t, filepath.Join(batch, "manifest.json"), `{
		"created_at":"2020-01-02T03:04:05Z","retain_days":7,"process_check":"ps","items":[
			{"action":"move","path":"~/history","resolved":"/fixture/history","backup":"20200102T030405Z/0001-history","bytes":3},
			{"action":"move","path":"~/projects","resolved":"/fixture/projects","backup":"20200102T030405Z/0002-projects","bytes":7},
			{"action":"prune-json-object","path":"~/.claude.json","resolved":"/fixture/.claude.json","backup":"20200102T030405Z/0003-.claude.json","field":"projects","bytes":0},
			{"action":"delete-credential","path":"fixture","resolved":"fixture","backup":"","bytes":0}
		]}`)
	file = filepath.Join(batch, "0001-history")
	dir = filepath.Join(batch, "0002-projects")
	writeFile(t, file, 3)
	writeFile(t, filepath.Join(dir, "a"), 2)
	writeFile(t, filepath.Join(dir, "nested", "b"), 5)
	writeJSON(t, filepath.Join(batch, "0003-.claude.json"), `{"projects":{"fixture":{}}}`)
	return file, dir
}

func TestScanLegacyRootAliasesPlanOnce(t *testing.T) {
	home := t.TempDir()
	t.Chdir(home)
	root := filepath.Join(home, "backups")
	writeLegacyMoveBatch(t, root)
	scanner := Scanner{Home: home, LegacyBackupRoots: []string{"backups", root, root}}
	inv, err := scanner.Scan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := claudeclean.NewPlan(inv, claudeclean.LevelHigh)
	if err != nil || len(plan.Steps) != 1 || !plan.Steps[0].LegacyBackup || len(plan.Warnings) != 0 {
		t.Fatalf("expected one verified batch: %+v, %v", plan, err)
	}

	t.Run("symlink root still warns", func(t *testing.T) {
		link := filepath.Join(home, "link")
		symlinkFixture(t, root, link)
		scanner.LegacyBackupRoots = []string{root, link}
		inv, err := scanner.Scan(t.Context())
		if err != nil || len(inv.Entries) != 1 || len(inv.Warnings) != 1 || !strings.Contains(inv.Warnings[0], "link") {
			t.Fatalf("expected the linked root to be rejected: %+v, %v", inv, err)
		}
	})
}

func TestScanRejectsUnverifiedLegacyMoves(t *testing.T) {
	for _, change := range []string{"file", "directory", "same batch total", "nested symlink"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			file, dir := writeLegacyMoveBatch(t, root)
			switch change {
			case "file":
				writeFile(t, file, 4)
			case "directory":
				writeFile(t, filepath.Join(dir, "nested", "b"), 4)
			case "same batch total":
				writeFile(t, file, 2)
				writeFile(t, filepath.Join(dir, "extra"), 1)
			case "nested symlink":
				symlinkFixture(t, file, filepath.Join(dir, "link"))
			}
			scanner := Scanner{Home: t.TempDir(), LegacyBackupRoots: []string{root}}
			inv, err := scanner.Scan(t.Context())
			if err != nil || len(inv.Entries) != 0 || len(inv.Warnings) != 1 {
				t.Fatalf("expected changed batch to be skipped with a warning: %+v, %v", inv, err)
			}
		})
	}
}

func TestScanLeavesUnprovenLegacyBackupsAlone(t *testing.T) {
	const stamp = "20261211T194812Z"
	const empty = `{"created_at":"2026-12-11T19:48:12Z","retain_days":0,"process_check":"","items":null}`
	for _, tc := range []struct {
		name, batch, manifest            string
		payload, manifestLink, batchLink bool
	}{
		{name: "bare name", batch: stamp},
		{name: "unrelated directory", batch: "other", manifest: empty},
		{name: "invalid calendar date", batch: "20260230T194812Z", manifest: empty},
		{name: "zero suffix", batch: stamp + ".0", manifest: empty},
		{name: "padded suffix", batch: stamp + ".01", manifest: empty},
		{name: "outside collision range", batch: stamp + ".100", manifest: empty},
		{name: "stamp contains fractional seconds", batch: "20261211T194812.5Z", manifest: empty},
		{name: "corrupt", batch: stamp, manifest: "broken JSON"},
		{name: "created-at only", batch: stamp, manifest: `{"created_at":"2026-12-11T19:48:12Z"}`},
		{name: "wrong second", batch: stamp, manifest: strings.Replace(empty, "19:48:12", "19:48:13", 1)},
		{name: "foreign payload", batch: stamp, manifest: empty, payload: true},
		{name: "manifest symlink", batch: stamp, manifest: empty, manifestLink: true},
		{name: "batch symlink", batch: stamp, manifest: empty, batchLink: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			batch := filepath.Join(root, tc.batch)
			if tc.batchLink {
				target := t.TempDir()
				writeJSON(t, filepath.Join(target, "manifest.json"), tc.manifest)
				symlinkFixture(t, target, batch)
			} else if tc.manifestLink {
				target := filepath.Join(t.TempDir(), "manifest.json")
				writeJSON(t, target, tc.manifest)
				if err := os.Mkdir(batch, 0o700); err != nil {
					t.Fatal(err)
				}
				symlinkFixture(t, target, filepath.Join(batch, "manifest.json"))
			} else if tc.manifest != "" {
				writeJSON(t, filepath.Join(batch, "manifest.json"), tc.manifest)
			} else if err := os.Mkdir(batch, 0o700); err != nil {
				t.Fatal(err)
			}
			if tc.payload {
				writeFile(t, filepath.Join(batch, "0001-unrelated"), 20)
			}
			scanner := &Scanner{Home: t.TempDir(), GOOS: runtime.GOOS, LegacyBackupRoots: []string{root}}
			inv, err := scanner.Scan(context.Background())
			if err != nil || len(inv.Entries) != 0 || len(inv.Warnings) == 0 {
				t.Fatalf("unproven batch should be skipped with a warning: %+v, %v", inv, err)
			}
		})
	}
}

func TestScanDoesNotTrustPayloadPathsInLegacyManifest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra bool
	}{
		{name: "unlisted file", extra: true},
		{name: "backup recorded in a different batch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			batch := filepath.Join(root, "20261211T194812Z")
			manifest := legacyManifestFixture(t, batch)
			writeFile(t, filepath.Join(batch, "0001-.claude.json"), 20)
			if tc.extra {
				writeFile(t, filepath.Join(batch, "unrelated.txt"), 10)
			} else {
				manifest = strings.ReplaceAll(manifest, "20261211T194812Z", "20261211T194812Z.1")
			}
			writeJSON(t, filepath.Join(batch, "manifest.json"), manifest)
			scanner := &Scanner{Home: t.TempDir(), GOOS: runtime.GOOS, LegacyBackupRoots: []string{root}}
			inv, err := scanner.Scan(context.Background())
			if err != nil || len(inv.Entries) != 0 || len(inv.Warnings) == 0 {
				t.Fatalf("unproven payload should be skipped with a warning: %+v, %v", inv, err)
			}
		})
	}
}
