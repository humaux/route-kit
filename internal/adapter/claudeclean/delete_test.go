package claudeclean

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/humaux/route-kit/internal/app"
	"github.com/humaux/route-kit/internal/domain/claudeclean"
)

func TestClaudeApplyRechecksLegacyMoveSize(t *testing.T) {
	root := t.TempDir()
	file, _ := writeLegacyMoveBatch(t, root)
	scanner := &Scanner{Home: t.TempDir(), LegacyBackupRoots: []string{root}}
	ports := app.ClaudePorts{Inventory: scanner, Remover: Remover{}}
	result, err := app.ClaudeApply(t.Context(), ports, app.ClaudeOptions{
		Level: claudeclean.LevelHigh, SkipProcessCheck: true,
		Confirm: func(plan claudeclean.Plan) error {
			if len(plan.Steps) != 1 || plan.Steps[0].Resolved != filepath.Dir(file) {
				t.Fatal("expected only the disposable batch")
			}
			return os.WriteFile(file, []byte("changed"), 0o600)
		},
	})
	got, readErr := os.ReadFile(file)
	if err == nil || result.Failure == nil || len(result.Deleted) != 0 || readErr != nil || string(got) != "changed" {
		t.Fatalf("expected changed payload to survive: err=%v, deleted=%d, read=%v", err, len(result.Deleted), readErr)
	}
}

func TestClaudeApplyRechecksDirectoriesAfterConfirmation(t *testing.T) {
	for _, target := range []string{"scratch", "legacy"} {
		t.Run(target, func(t *testing.T) {
			base := t.TempDir()
			t.Setenv("CLAUDE_CODE_TMPDIR", base)
			scanner := &Scanner{Home: t.TempDir(), GOOS: runtime.GOOS}
			dir := filepath.Join(base, "20261211T194812Z")
			if target == "scratch" {
				scanner.Data.Paths = []PathEntry{{Path: "{scratch}", Platform: "all", Layer: "medium", Kind: "dir"}}
				dir = filepath.Join(base, "claude-"+strconv.Itoa(os.Getuid()))
				if runtime.GOOS == "windows" {
					dir = filepath.Join(base, "claude")
				}
			} else {
				scanner.LegacyBackupRoots = []string{base}
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if target == "scratch" {
				ensureScratchFixtureOwner(t, dir)
			} else {
				const manifest = `{"created_at":"2026-12-11T19:48:12Z","retain_days":0,"process_check":"","items":null}`
				if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			ports := app.ClaudePorts{Inventory: scanner, Remover: Remover{}}
			sentinel := filepath.Join(dir, "unrelated")
			result, err := app.ClaudeApply(t.Context(), ports, app.ClaudeOptions{
				Level: claudeclean.LevelAll, SkipProcessCheck: true,
				Confirm: func(plan claudeclean.Plan) error {
					if len(plan.Steps) != 1 || plan.Steps[0].Resolved != dir {
						t.Fatal("expected only the disposable fixture")
					}
					if target == "scratch" {
						if err := os.Rename(dir, dir+"-original"); err != nil {
							t.Fatal(err)
						}
						sentinel = dir
					}
					return os.WriteFile(sentinel, []byte("unrelated"), 0o600)
				},
			})
			if len(result.Plan.Steps) != 1 {
				t.Fatalf("expected a verified %s before confirmation, got %d steps, warning: %v", target, len(result.Plan.Steps), result.Plan.Warnings)
			}
			got, readErr := os.ReadFile(sentinel)
			if err == nil || result.Failure == nil || len(result.Deleted) != 0 || readErr != nil || string(got) != "unrelated" {
				t.Fatalf("changed %s should be refused before deletion: err=%v, deleted=%d, sentinel=%v", target, err, len(result.Deleted), readErr)
			}
		})
	}
}
