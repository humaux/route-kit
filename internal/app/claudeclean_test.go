package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

type fakeClaudeInventory struct {
	inv claudeclean.Inventory
	err error
}

func (f fakeClaudeInventory) Scan(ctx context.Context) (claudeclean.Inventory, error) {
	return f.inv, f.err
}

type fakeClaudeMover struct {
	order  *[]string
	failOn string
	same   bool
	free   int64
	moved  []string
}

func (f *fakeClaudeMover) SameVolume(a, b string) (bool, error) { return f.same, nil }

func (f *fakeClaudeMover) FreeBytes(path string) (int64, error) { return f.free, nil }

func (f *fakeClaudeMover) Move(ctx context.Context, src, dst string) error {
	if f.order != nil {
		*f.order = append(*f.order, "move:"+src)
	}
	if f.failOn == src {
		return errors.New("move failed")
	}
	f.moved = append(f.moved, src)
	return nil
}

func (f *fakeClaudeMover) Restore(ctx context.Context, src, dst string) error {
	if f.order != nil {
		*f.order = append(*f.order, "restore:"+dst)
	}
	return nil
}

type fakeClaudeJSON struct {
	order  *[]string
	fields []string
	pruned []string
	kept   []string
}

func (f *fakeClaudeJSON) Copy(path, dst string) error {
	if f.order != nil {
		*f.order = append(*f.order, "copy:"+path)
	}
	return nil
}

func (f *fakeClaudeJSON) Restore(src, dst string) error {
	if f.order != nil {
		*f.order = append(*f.order, "restore:"+dst)
	}
	return nil
}

func (f *fakeClaudeJSON) RemoveFields(path string, fields []string) error {
	f.fields = append(f.fields, fields...)
	return nil
}

func (f *fakeClaudeJSON) PruneObject(path, field string, keep []string) error {
	if f.order != nil {
		*f.order = append(*f.order, "prune:"+path)
	}
	f.pruned = append(f.pruned, field)
	f.kept = append(f.kept, keep...)
	return nil
}

type fakeClaudeCredentials struct {
	deleted []string
}

func (f *fakeClaudeCredentials) Exists(ctx context.Context, service string) (bool, error) {
	return true, nil
}

func (f *fakeClaudeCredentials) Delete(ctx context.Context, service string) error {
	f.deleted = append(f.deleted, service)
	return nil
}

type fakeClaudeProcesses struct {
	running []string
	method  string
	err     error
}

func (f fakeClaudeProcesses) Check(ctx context.Context) (port.ProcessCheck, error) {
	if f.err != nil {
		return port.ProcessCheck{}, f.err
	}
	method := f.method
	if method == "" {
		method = "ps"
	}
	return port.ProcessCheck{Method: method, Running: f.running}, nil
}

type fakeClaudeBackup struct {
	dir      string
	manifest port.ClaudeBackupManifest
	batches  []port.ClaudeBackupBatch
	removed  []string
	loadErr  error
}

func (f *fakeClaudeBackup) Create(root string) (port.ClaudeBackupBatch, error) {
	f.dir = root + "/batch-1"
	f.manifest = port.ClaudeBackupManifest{CreatedAt: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)}
	return port.ClaudeBackupBatch{Dir: f.dir, CreatedAt: f.manifest.CreatedAt}, nil
}

func (f *fakeClaudeBackup) List(root string) ([]port.ClaudeBackupBatch, error) {
	return f.batches, nil
}

func (f *fakeClaudeBackup) Load(dir string) (port.ClaudeBackupManifest, error) {
	if f.loadErr != nil {
		return port.ClaudeBackupManifest{}, f.loadErr
	}
	return f.manifest, nil
}

func (f *fakeClaudeBackup) Save(dir string, manifest port.ClaudeBackupManifest) error {
	f.manifest = manifest
	return nil
}

func (f *fakeClaudeBackup) Remove(dir string) error {
	f.removed = append(f.removed, dir)
	return nil
}

func inventory(entries ...claudeclean.Entry) claudeclean.Inventory {
	return claudeclean.Inventory{Entries: entries, Protected: []string{"~/.claude/skills"}}
}

func TestClaudeApplyRefusesRunningClaude(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{running: []string{"/usr/local/bin/claude"}},
		Backup:    &fakeClaudeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelAll})
	if !errors.Is(err, ErrClaudeRunning) {
		t.Fatalf("err = %v, want %v", err, ErrClaudeRunning)
	}
}

func TestClaudeApplyNeedsConfirmForHighLayer(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude.json", Resolved: "/h/.claude.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindJSONField, Field: "userID",
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{},
		Backup:    &fakeClaudeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelAll})
	if !errors.Is(err, ErrConfirmRequired) {
		t.Fatalf("err = %v, want %v", err, ErrConfirmRequired)
	}

	var confirmed claudeclean.Plan
	ports.Backup = &fakeClaudeBackup{}
	if _, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot: t.TempDir(),
		Level:      claudeclean.LevelAll,
		Confirm:    func(plan claudeclean.Plan) error { confirmed = plan; return nil },
	}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(confirmed.Steps) != 1 {
		t.Fatalf("confirm received %d steps", len(confirmed.Steps))
	}
}

func TestClaudeApplyStopsOnFirstError(t *testing.T) {
	jsonEditor := &fakeClaudeJSON{}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(
			claudeclean.Entry{Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir},
			claudeclean.Entry{Path: "~/.claude/debug", Resolved: "/h/.claude/debug", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir},
		)},
		Mover:     &fakeClaudeMover{failOn: "/h/.claude/debug"},
		JSON:      jsonEditor,
		Processes: fakeClaudeProcesses{},
		Backup:    &fakeClaudeBackup{},
	}
	result, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelAll})
	if err == nil {
		t.Fatalf("a failing step must abort the run")
	}
	if len(result.Done) != 1 {
		t.Fatalf("done = %d, want the 1 step that succeeded", len(result.Done))
	}
	if result.BatchDir == "" {
		t.Fatalf("a partial run must still report its batch directory")
	}
}

func TestClaudeApplyMovesThenEditsThenCredentials(t *testing.T) {
	var order []string
	credentials := &fakeClaudeCredentials{}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(
			claudeclean.Entry{Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir},
			claudeclean.Entry{Path: "~/.claude.json", Resolved: "/h/.claude.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindJSONField, Field: "userID"},
			claudeclean.Entry{Path: "Claude Code-credentials", Resolved: "Claude Code-credentials", Level: claudeclean.LevelHigh, Kind: claudeclean.KindCredential},
		)},
		Mover:       &fakeClaudeMover{order: &order},
		JSON:        &fakeClaudeJSON{order: &order},
		Credentials: credentials,
		Processes:   fakeClaudeProcesses{},
		Backup:      &fakeClaudeBackup{},
	}
	result, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot: t.TempDir(),
		Level:      claudeclean.LevelAll,
		Confirm:    func(claudeclean.Plan) error { return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(result.Done) != 3 {
		t.Fatalf("done = %d, want 3", len(result.Done))
	}
	if !reflect.DeepEqual(credentials.deleted, []string{"Claude Code-credentials"}) {
		t.Fatalf("credentials deleted = %v", credentials.deleted)
	}
	if result.Done[2].Backup != "" {
		t.Fatalf("credentials must not be backed up, got %q", result.Done[2].Backup)
	}
	if got := len(order); got != 2 {
		t.Fatalf("mover/editor call order = %v", order)
	}
	if order[0] != "move:/h/.claude/cache" || order[1] != "copy:/h/.claude.json" {
		t.Fatalf("order = %v", order)
	}
	if !reflect.DeepEqual(result.Plan.Steps[2].Action, claudeclean.ActionDeleteCredential) {
		t.Fatalf("credential step is not last: %v", result.Plan.Steps)
	}
}

func TestClaudeApplyReportsRetainDays(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{},
		Backup:    &fakeClaudeBackup{},
	}
	result, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelAll, RetainDays: 3})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.RetainDays != 3 {
		t.Fatalf("retain days = %d, want 3", result.RetainDays)
	}
	result, err = ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelAll, RetainDays: 0})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.RetainDays != DefaultRetainDays {
		t.Fatalf("retain days fell back to %d, want %d", result.RetainDays, DefaultRetainDays)
	}
}

func TestClaudeRestoreIsReverseAndSkipsCredentials(t *testing.T) {
	var order []string
	created := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	backup := &fakeClaudeBackup{manifest: port.ClaudeBackupManifest{
		CreatedAt:  created,
		RetainDays: 7,
		Items: []port.ClaudeBackupItem{
			{Action: claudeclean.ActionMove, Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Backup: "/b/1-cache"},
			{Action: claudeclean.ActionRemoveJSONField, Path: "~/.claude.json", Resolved: "/h/.claude.json", Backup: "/b/2-.claude.json"},
			{Action: claudeclean.ActionDeleteCredential, Path: "Claude Code-credentials", Resolved: "Claude Code-credentials"},
		},
	}}
	ports := ClaudePorts{
		Mover:  &fakeClaudeMover{order: &order},
		JSON:   &fakeClaudeJSON{order: &order},
		Backup: backup,
	}
	result, err := ClaudeRestore(context.Background(), ports, "/b", created.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(order, []string{"restore:/h/.claude.json", "restore:/h/.claude/cache"}) {
		t.Fatalf("restore order = %v", order)
	}
	if len(result.Restored) != 2 || len(result.Skipped) != 1 {
		t.Fatalf("restored = %d, skipped = %d", len(result.Restored), len(result.Skipped))
	}
}

func TestClaudeRestoreRefusesExpiredBatch(t *testing.T) {
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ports := ClaudePorts{Backup: &fakeClaudeBackup{manifest: port.ClaudeBackupManifest{CreatedAt: created, RetainDays: 7}}}
	_, err := ClaudeRestore(context.Background(), ports, "/b", created.AddDate(0, 0, 8))
	if !errors.Is(err, ErrBackupExpired) {
		t.Fatalf("err = %v, want %v", err, ErrBackupExpired)
	}
}

func TestClaudePurgeRemovesOnlyExpired(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	backup := &fakeClaudeBackup{
		batches: []port.ClaudeBackupBatch{
			{Dir: "/b/old"},
			{Dir: "/b/new"},
		},
		manifest: port.ClaudeBackupManifest{CreatedAt: now.AddDate(0, 0, -8), RetainDays: 7},
	}
	ports := ClaudePorts{Backup: backup}
	removed, err := ClaudePurgeBackup(context.Background(), ports, "/b", now, true)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(removed, []string{"/b/old", "/b/new"}) {
		t.Fatalf("removed = %v", removed)
	}
}

func TestClaudePlanPreservesExpiredBackups(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	backup := &fakeClaudeBackup{
		batches:  []port.ClaudeBackupBatch{{Dir: "/b/old"}},
		manifest: port.ClaudeBackupManifest{CreatedAt: now.AddDate(0, 0, -8), RetainDays: 7},
	}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory()},
		Backup:    backup,
	}
	result, err := ClaudePlan(context.Background(), ports, ClaudeOptions{BackupRoot: "/b", Level: claudeclean.LevelAll, Now: now})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(backup.removed) != 0 || !reflect.DeepEqual(result.Purged, []string{}) {
		t.Fatalf("plan removed %v, reported %v", backup.removed, result.Purged)
	}
	if !result.Plan.Empty() {
		t.Fatalf("empty inventory must yield an empty plan")
	}
}

func TestClaudeApplyPurgesOnlyAfterConfirmation(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	backup := &fakeClaudeBackup{
		batches:  []port.ClaudeBackupBatch{{Dir: "/b/old"}},
		manifest: port.ClaudeBackupManifest{CreatedAt: now.AddDate(0, 0, -8), RetainDays: 7},
	}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude.json", Resolved: "/h/.claude.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindJSONField, Field: "userID",
		})},
		Processes: fakeClaudeProcesses{},
		JSON:      &fakeClaudeJSON{},
		Backup:    backup,
	}
	opts := ClaudeOptions{BackupRoot: "/b", Level: claudeclean.LevelHigh, Now: now}
	opts.Confirm = func(claudeclean.Plan) error { return context.Canceled }
	if _, err := ClaudeApply(context.Background(), ports, opts); !errors.Is(err, context.Canceled) || len(backup.removed) != 0 {
		t.Fatalf("cancelled apply: err = %v, removed = %v", err, backup.removed)
	}
	opts.Confirm = func(claudeclean.Plan) error { return nil }
	result, err := ClaudeApply(context.Background(), ports, opts)
	if err != nil || !reflect.DeepEqual(result.Purged, []string{"/b/old"}) || !reflect.DeepEqual(backup.removed, result.Purged) {
		t.Fatalf("confirmed apply: err = %v, removed = %v, reported = %v", err, backup.removed, result.Purged)
	}
}

func TestClaudePlanSurfacesProtectedOverlap(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/skills/foo", Resolved: "/h/.claude/skills/foo", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Backup: &fakeClaudeBackup{},
	}
	_, err := ClaudePlan(context.Background(), ports, ClaudeOptions{Level: claudeclean.LevelAll, Now: time.Now()})
	if !errors.Is(err, claudeclean.ErrProtectedOverlap) {
		t.Fatalf("err = %v, want %v", err, claudeclean.ErrProtectedOverlap)
	}
}

func TestClaudeApplyRefusesInsufficientSpace(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: claudeclean.Inventory{Entries: []claudeclean.Entry{
			{Path: "~/Library/Application Support/Claude", Resolved: "/h/Library/Application Support/Claude", Level: claudeclean.LevelHigh, Kind: claudeclean.KindDir, Bytes: 1 << 30},
		}}},
		Mover:     &fakeClaudeMover{same: false, free: 1 << 20},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{},
		Backup:    &fakeClaudeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot: t.TempDir(),
		Level:      claudeclean.LevelHigh,
		Confirm:    func(claudeclean.Plan) error { return nil },
	})
	if err == nil {
		t.Fatalf("a cross-volume move without space must be refused")
	}
	if !errors.Is(err, port.ErrNotEnoughSpace) {
		t.Fatalf("err = %v, want ErrNotEnoughSpace", err)
	}
}

func TestClaudeApplySkipProcessCheckNeedsConfirm(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{err: port.ErrProcessCheckUnavailable},
		Backup:    &fakeClaudeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot:       t.TempDir(),
		Level:            claudeclean.LevelLow,
		SkipProcessCheck: true,
	})
	if !errors.Is(err, ErrConfirmRequired) {
		t.Fatalf("err = %v, want %v even for the low layer", err, ErrConfirmRequired)
	}
}

func TestClaudeApplySkipProcessCheckIsRecorded(t *testing.T) {
	backup := &fakeClaudeBackup{}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{err: port.ErrProcessCheckUnavailable},
		Backup:    backup,
	}
	result, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot:       t.TempDir(),
		Level:            claudeclean.LevelLow,
		SkipProcessCheck: true,
		Confirm:          func(plan claudeclean.Plan) error { return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.ProcessCheck != "skipped" {
		t.Fatalf("process check = %q, want skipped", result.ProcessCheck)
	}
	if backup.manifest.ProcessCheck != "skipped" {
		t.Fatalf("manifest process_check = %q, want skipped", backup.manifest.ProcessCheck)
	}
}

func TestClaudeApplyRecordsProcessMethod(t *testing.T) {
	backup := &fakeClaudeBackup{}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{method: "ps+lsof"},
		Backup:    backup,
	}
	result, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelLow})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.ProcessCheck != "ps+lsof" {
		t.Fatalf("process check = %q, want ps+lsof", result.ProcessCheck)
	}
	if backup.manifest.ProcessCheck != "ps+lsof" {
		t.Fatalf("manifest process_check = %q, want ps+lsof", backup.manifest.ProcessCheck)
	}
}

func TestClaudeApplyRefusesWhenProcessCheckUnavailable(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{err: port.ErrProcessCheckUnavailable},
		Backup:    &fakeClaudeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelLow})
	if !errors.Is(err, port.ErrProcessCheckUnavailable) {
		t.Fatalf("err = %v, want ErrProcessCheckUnavailable", err)
	}
}

func TestClaudePlanReportsPromptHistoryHints(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"cleanupPeriodDays":30,"env":{"X":"1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CODE_SKIP_PROMPT_HISTORY", "1")
	ports := ClaudePorts{Inventory: fakeClaudeInventory{inv: inventory()}}
	result, err := ClaudePlan(context.Background(), ports, ClaudeOptions{
		Level:     claudeclean.LevelAll,
		ConfigDir: dir,
		Now:       time.Now(),
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !result.SkipPromptHistory {
		t.Fatalf("skip_prompt_history = false, want true")
	}
	if result.CleanupPeriodDays == nil || *result.CleanupPeriodDays != 30 {
		t.Fatalf("cleanup_period_days = %v, want 30", result.CleanupPeriodDays)
	}
}

func TestClaudePlanWithoutSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CODE_SKIP_PROMPT_HISTORY", "")
	ports := ClaudePorts{Inventory: fakeClaudeInventory{inv: inventory()}}
	result, err := ClaudePlan(context.Background(), ports, ClaudeOptions{Level: claudeclean.LevelAll, ConfigDir: dir, Now: time.Now()})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if result.SkipPromptHistory {
		t.Fatalf("skip_prompt_history = true, want false")
	}
	if result.CleanupPeriodDays != nil {
		t.Fatalf("cleanup_period_days = %v, want nil", *result.CleanupPeriodDays)
	}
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

func TestClaudeApplyDeletesCredentialFiles(t *testing.T) {
	files := &fakeCredentialFiles{}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/.credentials.json", Resolved: "/h/.claude/.credentials.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindCredentialFile,
		})},
		Mover:           &fakeClaudeMover{},
		JSON:            &fakeClaudeJSON{},
		CredentialFiles: files,
		Processes:       fakeClaudeProcesses{},
		Backup:          &fakeClaudeBackup{},
	}
	result, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot: t.TempDir(),
		Level:      claudeclean.LevelHigh,
		Confirm:    func(claudeclean.Plan) error { return nil },
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(files.deleted, []string{"/h/.claude/.credentials.json"}) {
		t.Fatalf("credential files deleted = %v", files.deleted)
	}
	if len(result.Done) != 1 || result.Done[0].Backup != "" {
		t.Fatalf("done = %+v, want one item without a backup", result.Done)
	}
}

func TestClaudeApplyNeedsTheCredentialFileStore(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/.credentials.json", Resolved: "/h/.claude/.credentials.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindCredentialFile,
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      &fakeClaudeJSON{},
		Processes: fakeClaudeProcesses{},
		Backup:    &fakeClaudeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot: t.TempDir(),
		Level:      claudeclean.LevelHigh,
		Confirm:    func(claudeclean.Plan) error { return nil },
	})
	if err == nil {
		t.Fatalf("apply without a credential file store must fail")
	}
}

func TestClaudeRestoreSkipsCredentialFiles(t *testing.T) {
	created := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	backup := &fakeClaudeBackup{manifest: port.ClaudeBackupManifest{
		CreatedAt:  created,
		RetainDays: 7,
		Items: []port.ClaudeBackupItem{
			{Action: claudeclean.ActionDeleteCredential, Path: "~/.claude/.credentials.json", Resolved: "/h/.claude/.credentials.json"},
		},
	}}
	result, err := ClaudeRestore(context.Background(), ClaudePorts{Backup: backup}, "/b", created.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(result.Restored) != 0 || len(result.Skipped) != 1 {
		t.Fatalf("restored = %d, skipped = %d", len(result.Restored), len(result.Skipped))
	}
}

func TestClaudeApplyPrunesTheProjectObject(t *testing.T) {
	editor := &fakeClaudeJSON{}
	ports := ClaudePorts{
		Inventory: fakeClaudeInventory{inv: inventory(claudeclean.Entry{
			Path:      "~/.claude.json",
			Resolved:  "/h/.claude.json",
			Level:     claudeclean.LevelMedium,
			Kind:      claudeclean.KindJSONSubfield,
			Field:     "projects",
			Subfields: []string{"mcpServers", "mcpContextUris"},
		})},
		Mover:     &fakeClaudeMover{},
		JSON:      editor,
		Processes: fakeClaudeProcesses{},
		Backup:    &fakeClaudeBackup{},
	}
	result, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelMedium})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(editor.pruned, []string{"projects"}) {
		t.Fatalf("pruned = %v", editor.pruned)
	}
	if !reflect.DeepEqual(editor.kept, []string{"mcpServers", "mcpContextUris"}) {
		t.Fatalf("kept = %v", editor.kept)
	}
	if len(result.Done) != 1 || result.Done[0].Backup == "" {
		t.Fatalf("done = %+v, want a restorable step with a backup", result.Done)
	}
	if result.Done[0].Action != claudeclean.ActionPruneJSONObject {
		t.Fatalf("action = %s", result.Done[0].Action)
	}
}

func TestClaudeRestoreRestoresAPrunedObject(t *testing.T) {
	created := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	var order []string
	backup := &fakeClaudeBackup{manifest: port.ClaudeBackupManifest{
		CreatedAt:  created,
		RetainDays: 7,
		Items: []port.ClaudeBackupItem{
			{Action: claudeclean.ActionPruneJSONObject, Path: "~/.claude.json", Resolved: "/h/.claude.json", Field: "projects", Backup: "/b/1-.claude.json"},
		},
	}}
	result, err := ClaudeRestore(context.Background(), ClaudePorts{JSON: &fakeClaudeJSON{order: &order}, Backup: backup}, "/b", created.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(order, []string{"restore:/h/.claude.json"}) {
		t.Fatalf("order = %v", order)
	}
	if len(result.Restored) != 1 || len(result.Skipped) != 0 {
		t.Fatalf("restored = %d, skipped = %d", len(result.Restored), len(result.Skipped))
	}
}
