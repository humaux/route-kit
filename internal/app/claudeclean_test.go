package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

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

type fakeMover struct {
	order  *[]string
	failOn string
	same   bool
	free   int64
	moved  []string
}

func (f *fakeMover) SameVolume(a, b string) (bool, error) { return f.same, nil }

func (f *fakeMover) FreeBytes(path string) (int64, error) { return f.free, nil }

func (f *fakeMover) Move(ctx context.Context, src, dst string) error {
	if f.order != nil {
		*f.order = append(*f.order, "move:"+src)
	}
	if f.failOn == src {
		return errors.New("move failed")
	}
	f.moved = append(f.moved, src)
	return nil
}

func (f *fakeMover) Restore(ctx context.Context, src, dst string) error {
	if f.order != nil {
		*f.order = append(*f.order, "restore:"+dst)
	}
	return nil
}

type fakeJSON struct {
	order  *[]string
	fields []string
}

func (f *fakeJSON) Copy(path, dst string) error {
	if f.order != nil {
		*f.order = append(*f.order, "copy:"+path)
	}
	return nil
}

func (f *fakeJSON) RemoveFields(path string, fields []string) error {
	f.fields = append(f.fields, fields...)
	return nil
}

type fakeCredentials struct {
	deleted []string
}

func (f *fakeCredentials) Exists(ctx context.Context, service string) (bool, error) {
	return true, nil
}

func (f *fakeCredentials) Delete(ctx context.Context, service string) error {
	f.deleted = append(f.deleted, service)
	return nil
}

type fakeProcesses struct {
	running []string
	err     error
}

func (f fakeProcesses) Running(ctx context.Context) ([]string, error) {
	return f.running, f.err
}

type fakeBackup struct {
	dir      string
	manifest port.ClaudeBackupManifest
	batches  []port.ClaudeBackupBatch
	removed  []string
	loadErr  error
}

func (f *fakeBackup) Create(root string) (port.ClaudeBackupBatch, error) {
	f.dir = root + "/batch-1"
	f.manifest = port.ClaudeBackupManifest{CreatedAt: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)}
	return port.ClaudeBackupBatch{Dir: f.dir, CreatedAt: f.manifest.CreatedAt}, nil
}

func (f *fakeBackup) List(root string) ([]port.ClaudeBackupBatch, error) {
	return f.batches, nil
}

func (f *fakeBackup) Load(dir string) (port.ClaudeBackupManifest, error) {
	if f.loadErr != nil {
		return port.ClaudeBackupManifest{}, f.loadErr
	}
	return f.manifest, nil
}

func (f *fakeBackup) Save(dir string, manifest port.ClaudeBackupManifest) error {
	f.manifest = manifest
	return nil
}

func (f *fakeBackup) Remove(dir string) error {
	f.removed = append(f.removed, dir)
	return nil
}

func inventory(entries ...claudeclean.Entry) claudeclean.Inventory {
	return claudeclean.Inventory{Entries: entries, Protected: []string{"~/.claude/skills"}}
}

func TestClaudeApplyRefusesRunningClaude(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeMover{},
		JSON:      &fakeJSON{},
		Processes: fakeProcesses{running: []string{"/usr/local/bin/claude"}},
		Backup:    &fakeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelAll})
	if !errors.Is(err, ErrClaudeRunning) {
		t.Fatalf("err = %v, want %v", err, ErrClaudeRunning)
	}
}

func TestClaudeApplyNeedsConfirmForHighLayer(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude.json", Resolved: "/h/.claude.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindJSONField, Field: "userID",
		})},
		Mover:     &fakeMover{},
		JSON:      &fakeJSON{},
		Processes: fakeProcesses{},
		Backup:    &fakeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{BackupRoot: t.TempDir(), Level: claudeclean.LevelAll})
	if !errors.Is(err, ErrConfirmRequired) {
		t.Fatalf("err = %v, want %v", err, ErrConfirmRequired)
	}

	var confirmed claudeclean.Plan
	ports.Backup = &fakeBackup{}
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
	jsonEditor := &fakeJSON{}
	ports := ClaudePorts{
		Inventory: fakeInventory{inv: inventory(
			claudeclean.Entry{Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir},
			claudeclean.Entry{Path: "~/.claude/debug", Resolved: "/h/.claude/debug", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir},
		)},
		Mover:     &fakeMover{failOn: "/h/.claude/debug"},
		JSON:      jsonEditor,
		Processes: fakeProcesses{},
		Backup:    &fakeBackup{},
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
	credentials := &fakeCredentials{}
	ports := ClaudePorts{
		Inventory: fakeInventory{inv: inventory(
			claudeclean.Entry{Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir},
			claudeclean.Entry{Path: "~/.claude.json", Resolved: "/h/.claude.json", Level: claudeclean.LevelHigh, Kind: claudeclean.KindJSONField, Field: "userID"},
			claudeclean.Entry{Path: "Claude Code-credentials", Resolved: "Claude Code-credentials", Level: claudeclean.LevelHigh, Kind: claudeclean.KindCredential},
		)},
		Mover:       &fakeMover{order: &order},
		JSON:        &fakeJSON{order: &order},
		Credentials: credentials,
		Processes:   fakeProcesses{},
		Backup:      &fakeBackup{},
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
		Inventory: fakeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Mover:     &fakeMover{},
		JSON:      &fakeJSON{},
		Processes: fakeProcesses{},
		Backup:    &fakeBackup{},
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
	backup := &fakeBackup{manifest: port.ClaudeBackupManifest{
		CreatedAt:  created,
		RetainDays: 7,
		Items: []port.ClaudeBackupItem{
			{Action: claudeclean.ActionMove, Path: "~/.claude/cache", Resolved: "/h/.claude/cache", Backup: "/b/1-cache"},
			{Action: claudeclean.ActionRemoveJSONField, Path: "~/.claude.json", Resolved: "/h/.claude.json", Backup: "/b/2-.claude.json"},
			{Action: claudeclean.ActionDeleteCredential, Path: "Claude Code-credentials", Resolved: "Claude Code-credentials"},
		},
	}}
	ports := ClaudePorts{
		Mover:  &fakeMover{order: &order},
		JSON:   &fakeJSON{order: &order},
		Backup: backup,
	}
	result, err := ClaudeRestore(context.Background(), ports, "/b", created.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(order, []string{"copy:/b/2-.claude.json", "restore:/h/.claude/cache"}) {
		t.Fatalf("restore order = %v", order)
	}
	if len(result.Restored) != 2 || len(result.Skipped) != 1 {
		t.Fatalf("restored = %d, skipped = %d", len(result.Restored), len(result.Skipped))
	}
}

func TestClaudeRestoreRefusesExpiredBatch(t *testing.T) {
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ports := ClaudePorts{Backup: &fakeBackup{manifest: port.ClaudeBackupManifest{CreatedAt: created, RetainDays: 7}}}
	_, err := ClaudeRestore(context.Background(), ports, "/b", created.AddDate(0, 0, 8))
	if !errors.Is(err, ErrBackupExpired) {
		t.Fatalf("err = %v, want %v", err, ErrBackupExpired)
	}
}

func TestClaudePurgeRemovesOnlyExpired(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	backup := &fakeBackup{
		batches: []port.ClaudeBackupBatch{
			{Dir: "/b/old"},
			{Dir: "/b/new"},
		},
		manifest: port.ClaudeBackupManifest{CreatedAt: now.AddDate(0, 0, -8), RetainDays: 7},
	}
	ports := ClaudePorts{Backup: backup}
	removed, err := ClaudePurgeBackup(context.Background(), ports, "/b", now)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(removed, []string{"/b/old", "/b/new"}) {
		t.Fatalf("removed = %v", removed)
	}
}

func TestClaudePlanPurgesBeforePlanning(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	backup := &fakeBackup{
		batches:  []port.ClaudeBackupBatch{{Dir: "/b/old"}},
		manifest: port.ClaudeBackupManifest{CreatedAt: now.AddDate(0, 0, -8), RetainDays: 7},
	}
	ports := ClaudePorts{
		Inventory: fakeInventory{inv: inventory()},
		Backup:    backup,
	}
	result, err := ClaudePlan(context.Background(), ports, ClaudeOptions{BackupRoot: "/b", Level: claudeclean.LevelAll, Now: now})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(result.Purged, []string{"/b/old"}) {
		t.Fatalf("purged = %v", result.Purged)
	}
	if !result.Plan.Empty() {
		t.Fatalf("empty inventory must yield an empty plan")
	}
}

func TestClaudePlanSurfacesProtectedOverlap(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeInventory{inv: inventory(claudeclean.Entry{
			Path: "~/.claude/skills/foo", Resolved: "/h/.claude/skills/foo", Level: claudeclean.LevelLow, Kind: claudeclean.KindDir,
		})},
		Backup: &fakeBackup{},
	}
	_, err := ClaudePlan(context.Background(), ports, ClaudeOptions{Level: claudeclean.LevelAll, Now: time.Now()})
	if !errors.Is(err, claudeclean.ErrProtectedOverlap) {
		t.Fatalf("err = %v, want %v", err, claudeclean.ErrProtectedOverlap)
	}
}

func TestClaudeApplyRefusesInsufficientSpace(t *testing.T) {
	ports := ClaudePorts{
		Inventory: fakeInventory{inv: claudeclean.Inventory{Entries: []claudeclean.Entry{
			{Path: "~/Library/Application Support/Claude", Resolved: "/h/Library/Application Support/Claude", Level: claudeclean.LevelHigh, Kind: claudeclean.KindDir, Bytes: 1 << 30},
		}}},
		Mover:     &fakeMover{same: false, free: 1 << 20},
		JSON:      &fakeJSON{},
		Processes: fakeProcesses{},
		Backup:    &fakeBackup{},
	}
	_, err := ClaudeApply(context.Background(), ports, ClaudeOptions{
		BackupRoot: t.TempDir(),
		Level:      claudeclean.LevelHigh,
		Confirm:    func(claudeclean.Plan) error { return nil },
	})
	if err == nil {
		t.Fatalf("a cross-volume move without space must be refused")
	}
	if !errors.Is(err, claudeclean.ErrNotEnoughSpace) {
		t.Fatalf("err = %v, want ErrNotEnoughSpace", err)
	}
}
