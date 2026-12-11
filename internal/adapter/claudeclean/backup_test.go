package claudeclean

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

func manifestFixture(created time.Time) port.ClaudeBackupManifest {
	return port.ClaudeBackupManifest{
		CreatedAt:  created,
		RetainDays: 7,
		Items: []port.ClaudeBackupItem{
			{Action: claudeclean.ActionMove, Path: "~/.claude/cache", Bytes: 42},
		},
	}
}

func TestMoveRestoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "home/.claude/cache")
	writeFile(t, filepath.Join(src, "a.bin"), 16)
	writeFile(t, filepath.Join(src, "nested/b.bin"), 32)

	stamp := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	store := BackupStore{Now: func() time.Time { return stamp }}
	batch, err := store.Create(filepath.Join(root, "backups"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	dst := filepath.Join(batch.Dir, "0001-cache")

	ctx := context.Background()
	if err := (Mover{}).Move(ctx, src, dst); err != nil {
		t.Fatalf("move: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source still exists after move")
	}
	if _, err := os.Stat(filepath.Join(dst, "nested/b.bin")); err != nil {
		t.Fatalf("backup is incomplete: %v", err)
	}
	if err := (Mover{}).Restore(ctx, dst, src); err != nil {
		t.Fatalf("restore: %v", err)
	}
	info, err := os.Stat(filepath.Join(src, "nested/b.bin"))
	if err != nil || info.Size() != 32 {
		t.Fatalf("restore did not bring the file back: %v", err)
	}
}

func TestMoveRefusesExistingDestination(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "a")
	dst := filepath.Join(root, "b")
	writeFile(t, src, 1)
	writeFile(t, dst, 1)
	if err := (Mover{}).Move(context.Background(), src, dst); err == nil {
		t.Fatalf("moving onto an existing path must fail")
	}
}

func TestBackupManifestRoundTrip(t *testing.T) {
	root := t.TempDir()
	stamp := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	store := BackupStore{Now: func() time.Time { return stamp }}
	batch, err := store.Create(root)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if want := filepath.Join(root, "20261211T120000Z"); batch.Dir != want {
		t.Fatalf("batch dir = %q, want %q", batch.Dir, want)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(batch.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o700 {
			t.Fatalf("batch mode = %o, want 700", perm)
		}
		manifestInfo, err := os.Stat(filepath.Join(batch.Dir, manifestName))
		if err != nil {
			t.Fatal(err)
		}
		if perm := manifestInfo.Mode().Perm(); perm != 0o600 {
			t.Fatalf("manifest mode = %o, want 600", perm)
		}
	}

	manifest := manifestFixture(batch.CreatedAt)
	if err := store.Save(batch.Dir, manifest); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := store.Load(batch.Dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Items) != 1 || loaded.Items[0].Path != "~/.claude/cache" {
		t.Fatalf("manifest round trip lost items: %+v", loaded)
	}
	batches, err := store.List(root)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(batches) != 1 || batches[0].Bytes != 42 {
		t.Fatalf("batches = %+v", batches)
	}
}

func TestBackupCreateIsCollisionSafe(t *testing.T) {
	root := t.TempDir()
	stamp := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	store := BackupStore{Now: func() time.Time { return stamp }}
	first, err := store.Create(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(root)
	if err != nil {
		t.Fatal(err)
	}
	if first.Dir == second.Dir {
		t.Fatalf("second batch reused %s", first.Dir)
	}
}

func TestBackupRemoveRefusesNonBatch(t *testing.T) {
	root := t.TempDir()
	store := BackupStore{}
	plain := filepath.Join(root, "not-a-batch")
	if err := os.MkdirAll(plain, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(plain); err == nil {
		t.Fatalf("removing a directory without a manifest must fail")
	}
	if _, err := os.Stat(plain); err != nil {
		t.Fatalf("refused removal must keep the directory: %v", err)
	}
	batch, err := store.Create(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(batch.Dir); err != nil {
		t.Fatalf("remove batch: %v", err)
	}
	if _, err := os.Stat(batch.Dir); !os.IsNotExist(err) {
		t.Fatalf("batch was not removed")
	}
}
