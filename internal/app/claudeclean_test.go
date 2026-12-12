package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

type fakeInventory struct {
	inv claudeclean.Inventory
	err error
}

func (f fakeInventory) Scan(ctx context.Context) (claudeclean.Inventory, error) {
	return f.inv, f.err
}

type fakeRemover struct {
	deleted []string
	err     error
	failOn  string
}

func (f *fakeRemover) Delete(ctx context.Context, step claudeclean.Step) error {
	path := step.Resolved
	if f.err != nil {
		return f.err
	}
	if f.failOn != "" && path == f.failOn {
		return errors.New("fake delete failure with private fixture detail")
	}
	f.deleted = append(f.deleted, path)
	return nil
}

type fakeJSON struct {
	removed [][]string
	pruned  []string
	err     error
}

func (f *fakeJSON) RemoveFields(path string, fields []string) error {
	if f.err != nil {
		return f.err
	}
	f.removed = append(f.removed, append([]string{path}, fields...))
	return nil
}

func (f *fakeJSON) PruneObject(path, field string, keep []string) error {
	if f.err != nil {
		return f.err
	}
	f.pruned = append(f.pruned, path+"#"+field)
	return nil
}

type fakeCredentials struct {
	exists  bool
	deleted []string
	err     error
}

func (f *fakeCredentials) Exists(ctx context.Context, service string) (bool, error) {
	return f.exists, nil
}

func (f *fakeCredentials) Delete(ctx context.Context, service string) error {
	if f.err != nil {
		return f.err
	}
	f.deleted = append(f.deleted, service)
	return nil
}

type fakeCredentialFiles struct {
	deleted []string
	err     error
}

func (f *fakeCredentialFiles) Delete(path string) error {
	if f.err != nil {
		return f.err
	}
	f.deleted = append(f.deleted, path)
	return nil
}

type fakeProcesses struct {
	check port.ProcessCheck
	err   error
}

func (f fakeProcesses) Check(ctx context.Context) (port.ProcessCheck, error) {
	return f.check, f.err
}

type fakeClaude struct {
	inv     *fakeInventory
	remover *fakeRemover
	json    *fakeJSON
	creds   *fakeCredentials
	files   *fakeCredentialFiles
	procs   fakeProcesses
}

func newFakeClaude(entries ...claudeclean.Entry) *fakeClaude {
	return &fakeClaude{
		inv:     &fakeInventory{inv: inventory(entries...)},
		remover: &fakeRemover{},
		json:    &fakeJSON{},
		creds:   &fakeCredentials{exists: true},
		files:   &fakeCredentialFiles{},
		procs:   fakeProcesses{check: port.ProcessCheck{Method: "ps"}},
	}
}

func (f *fakeClaude) ports() ClaudePorts {
	return ClaudePorts{
		Inventory:       f.inv,
		Remover:         f.remover,
		JSON:            f.json,
		Credentials:     f.creds,
		CredentialFiles: f.files,
		Processes:       f.procs,
	}
}

func inventory(entries ...claudeclean.Entry) claudeclean.Inventory {
	return claudeclean.Inventory{
		Root:    claudeclean.ConfigRoot{Path: "~/.claude", Source: claudeclean.RootDefault},
		Entries: entries,
	}
}

func dirEntry(path string, level claudeclean.Level, bytes int64) claudeclean.Entry {
	return claudeclean.Entry{Path: path, Resolved: path, Level: level, Kind: claudeclean.KindDir, Bytes: bytes}
}

func TestClaudeApplyRefusesRunningClaude(t *testing.T) {
	f := newFakeClaude(dirEntry("~/.claude/cache", claudeclean.LevelLow, 10))
	f.procs = fakeProcesses{check: port.ProcessCheck{Method: "ps", Running: []string{"claude"}}}
	_, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{Level: claudeclean.LevelAll})
	if !errors.Is(err, ErrClaudeRunning) {
		t.Fatalf("err = %v, want ErrClaudeRunning", err)
	}
	if len(f.remover.deleted) != 0 {
		t.Fatalf("deleted %v although Claude was running", f.remover.deleted)
	}
}

func TestClaudeApplyNeedsConfirmForEveryLayer(t *testing.T) {
	for _, level := range []claudeclean.Level{claudeclean.LevelLow, claudeclean.LevelMedium, claudeclean.LevelHigh} {
		f := newFakeClaude(dirEntry("~/.claude/cache", level, 10))
		_, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{Level: level})
		if !errors.Is(err, ErrConfirmRequired) {
			t.Fatalf("level %s: err = %v, want ErrConfirmRequired", level, err)
		}
		if len(f.remover.deleted) != 0 {
			t.Fatalf("level %s deleted %v without CONFIRM", level, f.remover.deleted)
		}
	}
}

func TestClaudeApplyRefusesWhenConfirmIsRejected(t *testing.T) {
	f := newFakeClaude(dirEntry("~/.claude/cache", claudeclean.LevelLow, 10))
	result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
		Level:   claudeclean.LevelAll,
		Confirm: func(claudeclean.Plan) error { return errors.New("input did not match CONFIRM") },
	})
	if err == nil || !strings.Contains(err.Error(), "CONFIRM") {
		t.Fatalf("err = %v, want the confirmation error", err)
	}
	if len(f.remover.deleted) != 0 {
		t.Fatalf("deleted %v although CONFIRM was rejected", f.remover.deleted)
	}
	if result.Failure != nil || len(result.Deleted) != 0 {
		t.Fatalf("confirmation rejection reported execution: %+v", result)
	}
}

func TestClaudeApplyDeletesThenEditsThenCredentials(t *testing.T) {
	f := newFakeClaude(
		claudeclean.Entry{Path: "Claude Code-credentials", Resolved: "Claude Code-credentials", Level: claudeclean.LevelHigh, Kind: claudeclean.KindCredential},
		claudeclean.Entry{Path: "~/.claude.json", Resolved: "~/.claude.json", Level: claudeclean.LevelMedium, Kind: claudeclean.KindJSONSubfield, Field: "projects", Subfields: []string{"mcpServers"}},
		claudeclean.Entry{Path: "~/.claude.json", Resolved: "~/.claude.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindJSONField, Field: "userID"},
		dirEntry("~/.claude/projects", claudeclean.LevelMedium, 2048),
	)
	confirmed := 0
	result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
		Level:            claudeclean.LevelAll,
		SkipProcessCheck: true,
		Confirm:          func(claudeclean.Plan) error { confirmed++; return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if confirmed != 1 {
		t.Fatalf("confirm called %d time(s), want 1", confirmed)
	}
	var got []string
	for _, step := range result.Deleted {
		got = append(got, step.Action.String())
	}
	want := []string{"delete", "prune-json-object", "remove-json-field", "delete-credential"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if len(f.remover.deleted) != 1 || f.remover.deleted[0] != "~/.claude/projects" {
		t.Fatalf("deleted = %v, want the projects directory", f.remover.deleted)
	}
	if len(f.json.pruned) != 1 || f.json.pruned[0] != "~/.claude.json#projects" {
		t.Fatalf("pruned = %v", f.json.pruned)
	}
	if len(f.json.removed) != 1 || f.json.removed[0][1] != "userID" {
		t.Fatalf("removed = %v", f.json.removed)
	}
	if len(f.creds.deleted) != 1 || f.creds.deleted[0] != "Claude Code-credentials" {
		t.Fatalf("credentials deleted = %v", f.creds.deleted)
	}
	if result.DeletedBytes != 2048 {
		t.Fatalf("deleted_bytes = %d, want 2048", result.DeletedBytes)
	}
}

func TestClaudeApplyStopsOnFirstError(t *testing.T) {
	for _, tc := range []struct {
		name   string
		index  int
		errMsg string
	}{
		{"first", 0, "step 1"},
		{"middle", 1, "step 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths := []string{"fixture/cache", "fixture/logs", "fixture/telemetry"}
			f := newFakeClaude(
				dirEntry(paths[2], claudeclean.LevelLow, 30),
				dirEntry(paths[0], claudeclean.LevelLow, 10),
				dirEntry(paths[1], claudeclean.LevelLow, 20),
			)
			f.remover.failOn = paths[tc.index]
			result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
				Level:   claudeclean.LevelAll,
				Confirm: func(claudeclean.Plan) error { return nil },
			})
			if err == nil || !strings.Contains(err.Error(), tc.errMsg) || strings.Contains(err.Error(), "private fixture detail") {
				t.Errorf("err = %v, want a safe %s failure", err, tc.errMsg)
			}
			if len(f.remover.deleted) != tc.index || len(result.Deleted) != tc.index || result.DeletedBytes != int64(10*tc.index) {
				t.Fatalf("delete calls = %v, deleted = %v, bytes = %d", f.remover.deleted, result.Deleted, result.DeletedBytes)
			}
			body, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				Failure *struct {
					Step       struct{ Path string }
					Unexecuted []struct{ Path string }
				}
			}
			if err := json.Unmarshal(body, &report); err != nil {
				t.Fatal(err)
			}
			if report.Failure == nil || report.Failure.Step.Path != paths[tc.index] {
				t.Fatalf("failed step missing from %s", body)
			}
			var remaining []string
			for _, step := range report.Failure.Unexecuted {
				remaining = append(remaining, step.Path)
			}
			if !reflect.DeepEqual(remaining, paths[tc.index+1:]) {
				t.Fatalf("unexecuted = %v, want %v", remaining, paths[tc.index+1:])
			}
		})
	}
}

func TestClaudeApplyDeletesALegacyBackupBatch(t *testing.T) {
	f := newFakeClaude(claudeclean.Entry{
		Path:         "~/route-kit-backups/20261211T194812Z",
		Resolved:     "/tmp/home/route-kit-backups/20261211T194812Z",
		Level:        claudeclean.LevelHigh,
		Kind:         claudeclean.KindDir,
		Bytes:        4096,
		LegacyBackup: true,
	})
	result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
		Level:            claudeclean.LevelAll,
		SkipProcessCheck: true,
		Confirm:          func(claudeclean.Plan) error { return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(f.remover.deleted) != 1 {
		t.Fatalf("deleted = %v, want the old batch", f.remover.deleted)
	}
	if !result.Deleted[0].LegacyBackup {
		t.Fatalf("the deleted item does not carry old_backup")
	}
	if result.Plan.LegacyBytes != 4096 {
		t.Fatalf("old_backup_bytes = %d, want 4096", result.Plan.LegacyBytes)
	}
}

func TestClaudeApplyRecordsTheProcessMethod(t *testing.T) {
	f := newFakeClaude(dirEntry("~/.claude/cache", claudeclean.LevelLow, 10))
	f.procs = fakeProcesses{check: port.ProcessCheck{Method: "ps+lsof"}}
	result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
		Level:   claudeclean.LevelAll,
		Confirm: func(claudeclean.Plan) error { return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.ProcessCheck != "ps+lsof" {
		t.Fatalf("process_check = %q", result.ProcessCheck)
	}
}

func TestClaudeApplySkipProcessCheckIsRecorded(t *testing.T) {
	f := newFakeClaude(dirEntry("~/.claude/cache", claudeclean.LevelLow, 10))
	result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
		Level:            claudeclean.LevelAll,
		SkipProcessCheck: true,
		Confirm:          func(claudeclean.Plan) error { return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.ProcessCheck != "skipped" {
		t.Fatalf("process_check = %q, want skipped", result.ProcessCheck)
	}
}

func TestClaudeApplyRefusesWhenTheProcessCheckIsUnavailable(t *testing.T) {
	f := newFakeClaude(dirEntry("~/.claude/cache", claudeclean.LevelLow, 10))
	f.procs = fakeProcesses{err: port.ErrProcessCheckUnavailable}
	result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{Level: claudeclean.LevelAll})
	if !errors.Is(err, port.ErrProcessCheckUnavailable) {
		t.Fatalf("err = %v, want ErrProcessCheckUnavailable", err)
	}
	if result.Failure != nil || len(result.Deleted) != 0 {
		t.Fatalf("preflight rejection reported execution: %+v", result)
	}
}

func TestClaudeApplyNothingToClean(t *testing.T) {
	f := newFakeClaude()
	called := false
	result, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
		Level:   claudeclean.LevelAll,
		Confirm: func(claudeclean.Plan) error { called = true; return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if called {
		t.Fatalf("confirm was called although there is nothing to clean")
	}
	if len(result.Deleted) != 0 {
		t.Fatalf("deleted = %v", result.Deleted)
	}
}

func TestClaudePlanSurfacesProtectedOverlap(t *testing.T) {
	f := newFakeClaude(dirEntry("~/.claude/settings.json", claudeclean.LevelMedium, 1))
	f.inv.inv.Protected = []string{"~/.claude/settings.json"}
	_, err := ClaudePlan(context.Background(), f.ports(), ClaudeOptions{Level: claudeclean.LevelAll})
	if !errors.Is(err, claudeclean.ErrProtectedOverlap) {
		t.Fatalf("err = %v, want ErrProtectedOverlap", err)
	}
}

func TestClaudeApplyDeletesCredentialFiles(t *testing.T) {
	f := newFakeClaude(claudeclean.Entry{
		Path: "~/.claude/.credentials.json", Resolved: "/tmp/home/.claude/.credentials.json",
		Level: claudeclean.LevelHigh, Kind: claudeclean.KindCredentialFile,
	})
	_, err := ClaudeApply(context.Background(), f.ports(), ClaudeOptions{
		Level:            claudeclean.LevelAll,
		SkipProcessCheck: true,
		Confirm:          func(claudeclean.Plan) error { return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(f.files.deleted) != 1 || f.files.deleted[0] != "/tmp/home/.claude/.credentials.json" {
		t.Fatalf("credential files deleted = %v", f.files.deleted)
	}
}

func TestClaudeApplyNeedsTheCredentialFileStore(t *testing.T) {
	f := newFakeClaude(claudeclean.Entry{
		Path: "~/.claude/.credentials.json", Resolved: "~/.claude/.credentials.json",
		Level: claudeclean.LevelHigh, Kind: claudeclean.KindCredentialFile,
	})
	ports := f.ports()
	ports.CredentialFiles = nil
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		Level:            claudeclean.LevelAll,
		SkipProcessCheck: true,
		Confirm:          func(claudeclean.Plan) error { return nil },
	})
	if err == nil || !strings.Contains(err.Error(), "credential files are not supported") {
		t.Fatalf("err = %v, want the platform refusal", err)
	}
}

func TestClaudePlanReportsTheCleanupPeriodHints(t *testing.T) {
	dir := t.TempDir()
	body := `{"cleanupPeriodDays": 14, "desktopSessionCleanupPeriodDays": 3}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFakeClaude()
	result, err := ClaudePlan(context.Background(), f.ports(), ClaudeOptions{Level: claudeclean.LevelAll, ConfigDir: dir})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.CleanupPeriodDays == nil || *result.CleanupPeriodDays != 14 {
		t.Fatalf("cleanup_period_days = %v", result.CleanupPeriodDays)
	}
	if result.DesktopSessionCleanupPeriodDays == nil || *result.DesktopSessionCleanupPeriodDays != 3 {
		t.Fatalf("desktop_session_cleanup_period_days = %v", result.DesktopSessionCleanupPeriodDays)
	}
}

func TestClaudePlanWithoutSettings(t *testing.T) {
	f := newFakeClaude()
	result, err := ClaudePlan(context.Background(), f.ports(), ClaudeOptions{Level: claudeclean.LevelAll, ConfigDir: t.TempDir()})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.CleanupPeriodDays != nil || result.DesktopSessionCleanupPeriodDays != nil {
		t.Fatalf("cleanup hints = %v/%v, want nil", result.CleanupPeriodDays, result.DesktopSessionCleanupPeriodDays)
	}
	if len(result.Plan.Warnings) != 0 {
		t.Fatalf("missing settings file produced warnings: %v", result.Plan.Warnings)
	}
}

func TestClaudePlanKeepsValidRetentionPeriod(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ body, invalid string }{
		{`{"cleanupPeriodDays":7,"desktopSessionCleanupPeriodDays":"private-fixture"}`, "desktopSessionCleanupPeriodDays"},
		{`{"cleanupPeriodDays":null,"desktopSessionCleanupPeriodDays":7}`, "cleanupPeriodDays"},
	} {
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := ClaudePlan(t.Context(), newFakeClaude().ports(), ClaudeOptions{ConfigDir: dir})
		valid, invalid := res.CleanupPeriodDays, res.DesktopSessionCleanupPeriodDays
		if tc.invalid == "cleanupPeriodDays" {
			valid, invalid = invalid, valid
		}
		want := []string{"settings.json contains an invalid " + tc.invalid + ". Its value is unknown."}
		if err != nil || valid == nil || *valid != 7 || invalid != nil || !reflect.DeepEqual(res.Plan.Warnings, want) {
			t.Errorf("expected only %s to be unknown, got %+v, %v", tc.invalid, res, err)
		}
	}
}

func TestClaudePlanUnavailableSettings(t *testing.T) {
	const fileWarning = "settings.json is unreadable or invalid. cleanupPeriodDays and desktopSessionCleanupPeriodDays are unknown."
	const cleanupWarning = "settings.json contains an invalid cleanupPeriodDays. Its value is unknown."
	const desktopWarning = "settings.json contains an invalid desktopSessionCleanupPeriodDays. Its value is unknown."
	for name, tc := range map[string]struct {
		body     string
		warnings []string
	}{
		"malformed":     {`{"private-fixture":`, []string{fileWarning}},
		"wrong type":    {`{"desktopSessionCleanupPeriodDays":"private-fixture"}`, []string{desktopWarning}},
		"not an object": {"null", []string{fileWarning}},
		"null period":   {`{"cleanupPeriodDays":null}`, []string{cleanupWarning}},
		"both invalid":  {`{"cleanupPeriodDays":null,"desktopSessionCleanupPeriodDays":"private-fixture"}`, []string{cleanupWarning, desktopWarning}},
		"directory":     {"", []string{fileWarning}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "settings.json")
			if tc.body == "" {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			f := newFakeClaude(dirEntry("~/.claude/cache", claudeclean.LevelLow, 10))
			f.inv.inv.Warnings = []string{"existing warning"}
			result, err := ClaudePlan(t.Context(), f.ports(), ClaudeOptions{ConfigDir: dir})
			if err != nil || len(result.Plan.Steps) != 1 || result.CleanupPeriodDays != nil || result.DesktopSessionCleanupPeriodDays != nil {
				t.Fatalf("expected the remaining plan with nil periods, got %+v, %v", result, err)
			}
			want := append([]string{"existing warning"}, tc.warnings...)
			if !reflect.DeepEqual(result.Plan.Warnings, want) {
				t.Fatalf("expected a fixed, redacted warning, got %q", result.Plan.Warnings)
			}
		})
	}
}

func TestClaudePlanMarksEveryPlanIrreversible(t *testing.T) {
	f := newFakeClaude(dirEntry("~/.claude/cache", claudeclean.LevelLow, 10))
	result, err := ClaudePlan(context.Background(), f.ports(), ClaudeOptions{Level: claudeclean.LevelAll})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !result.Plan.Irreversible {
		t.Fatalf("irreversible is false")
	}
	if !result.Plan.RequiresConfirm {
		t.Fatalf("requires_confirm is false for a low-layer step")
	}
	for _, step := range result.Plan.Steps {
		if !step.Confirm {
			t.Fatalf("step %s is not marked confirm", step.Path)
		}
	}
}
