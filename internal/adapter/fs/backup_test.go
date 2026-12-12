package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/humaux/route-kit/internal/port"
)

const legacyBackup = `{"timezone":"Pacific Standard Time","auto_timezone":false,"location_services":false,"location_known":false}`

func TestBackupCreateAndRejectInvalidReplacement(t *testing.T) {
	a := New()
	path := filepath.Join(t.TempDir(), "nested", "backup.json")
	want := port.SystemState{Timezone: "UTC"}
	if err := a.SaveBackup(path, want, false); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveBackup(path, port.SystemState{Timezone: " "}, true); err == nil {
		t.Fatal("accepted blank timezone")
	}
	if got, err := a.LoadBackup(path); err != nil || got != want {
		t.Fatalf("original backup: got %+v, %v, want %+v", got, err, want)
	}
}

func TestBackupRoundTripAndReplacement(t *testing.T) {
	a := New()
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := os.WriteFile(path, []byte(legacyBackup), 0o600); err != nil {
		t.Fatal(err)
	}
	want := port.SystemState{Timezone: "Pacific Standard Time"}
	if got, err := a.LoadBackup(path); err != nil || got != want {
		t.Fatalf("legacy backup: got %+v, %v", got, err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	want = port.SystemState{Timezone: "Asia/Shanghai", AutoTimezone: true, LocationKnown: true}
	if err := a.SaveBackup(path, want, true); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && (os.SameFile(before, after) || after.Mode().Perm() != 0o600) {
		t.Errorf("expected a new private file, same=%v mode=%v", os.SameFile(before, after), after.Mode())
	}
	if got, err := a.LoadBackup(path); err != nil || got != want {
		t.Fatalf("replacement: got %+v, %v, want %+v", got, err, want)
	}
}

func TestBackupRejectsLinksAndDirectories(t *testing.T) {
	for _, kind := range []string{"symlink", "hardlink", "directory"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "target")
			if err := os.WriteFile(target, []byte(legacyBackup), 0o600); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "backup.json")
			switch kind {
			case "symlink":
				if err := os.Symlink(target, path); err != nil {
					if runtime.GOOS == "windows" {
						t.Skipf("symlink unavailable: %v", err)
					}
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(target, path); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			a := New()
			if _, err := a.LoadBackup(path); err == nil {
				t.Error("LoadBackup accepted unsafe path")
			}
			if err := a.SaveBackup(path, port.SystemState{Timezone: "UTC"}, true); err == nil {
				t.Error("SaveBackup accepted unsafe path")
			}
			if data, err := os.ReadFile(target); err != nil || string(data) != legacyBackup {
				t.Fatalf("target changed: %q, %v", data, err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
				t.Fatalf("unexpected files after failed replacement: %v, %v", entries, err)
			}
		})
	}
}
