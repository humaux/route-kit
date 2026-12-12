package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/app"
	"github.com/humaux/route-kit/internal/domain/claudeclean"
)

func TestClaudeConfirmRejectsNullDevice(t *testing.T) {
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	stderr, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	oldInput, oldStderr, oldStdout := os.Stdin, os.Stderr, os.Stdout
	os.Stdin, os.Stderr, os.Stdout = input, stderr, stderr
	defer func() { os.Stdin, os.Stderr, os.Stdout = oldInput, oldStderr, oldStdout }()
	for _, skip := range []bool{false, true} {
		plan := claudeclean.Plan{Steps: []claudeclean.Step{{Path: "fixture-cache"}}}
		err := claudeConfirm(false, skip)(plan)
		if !errors.Is(err, app.ErrConfirmRequired) || !strings.Contains(err.Error(), "stdin is not a terminal") {
			t.Errorf("skip = %v, err = %v, want non-terminal refusal", skip, err)
		}
	}
	if info, err := stderr.Stat(); err != nil || info.Size() != 0 {
		t.Fatalf("null device wrote a confirmation prompt: stat = %v, err = %v", info, err)
	}
}

func TestClaudeVerbosePlanIdentifiesPreservedJSONSubkeys(t *testing.T) {
	output, err := os.CreateTemp(t.TempDir(), "plan")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	old := os.Stdout
	os.Stdout = output
	defer func() { os.Stdout = old }()
	printClaudePlan(app.ClaudePlanResult{Plan: claudeclean.Plan{
		Irreversible: true,
		Steps: []claudeclean.Step{{
			Path: "fixture.json", Field: "projects", Subfields: []string{"mcpServers"}, Level: claudeclean.LevelMedium,
			Action: claudeclean.ActionPruneJSONObject, Kind: claudeclean.KindJSONSubfield, Bytes: 24,
		}},
	}}, true)
	body, err := os.ReadFile(output.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cannot be undone", "medium", "24 B", "fixture.json → projects", "keep subkeys: mcpServers"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("plan missing %q", want)
		}
	}
}

func TestValidateClaudeFlagsRejectsSkipWithYes(t *testing.T) {
	skip, yes := true, true
	err := validateClaudeFlags(claudeFlags{skipCheck: &skip, yes: &yes})
	if !errors.Is(err, errFlagConflict) {
		t.Fatalf("err = %v, want errFlagConflict", err)
	}
}

func TestValidateClaudeFlagsAllowsSkipWithoutYes(t *testing.T) {
	skip, yes := true, false
	if err := validateClaudeFlags(claudeFlags{skipCheck: &skip, yes: &yes}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestValidateClaudeFlagsAllowsYesWithoutSkip(t *testing.T) {
	skip, yes := false, true
	if err := validateClaudeFlags(claudeFlags{skipCheck: &skip, yes: &yes}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestClaudeRootPrefersFlagOverEnvironment(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "env-dir"))

	root, err := claudeRoot(filepath.Join(home, "flag-dir"))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if root.Source != claudeclean.RootFlag {
		t.Fatalf("source = %s, want flag", root.Source)
	}
	if root.Path != filepath.Join(home, "flag-dir") {
		t.Fatalf("path = %q", root.Path)
	}

	root, err = claudeRoot("")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if root.Source != claudeclean.RootEnvironment {
		t.Fatalf("source = %s, want environment", root.Source)
	}
	if root.Path != filepath.Join(home, "env-dir") {
		t.Fatalf("path = %q", root.Path)
	}
}

func TestClaudeRootDefaultsToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	root, err := claudeRoot("")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if root.Source != claudeclean.RootDefault {
		t.Fatalf("source = %s, want default", root.Source)
	}
	if root.Path != filepath.Join(home, ".claude") {
		t.Fatalf("path = %q", root.Path)
	}
}

func TestClaudeRootExpandsTildeAndRelativePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	root, err := claudeRoot("~/nested/config")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if root.Path != filepath.Join(home, "nested", "config") {
		t.Fatalf("path = %q", root.Path)
	}

	root, err = claudeRoot("./relative")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !filepath.IsAbs(root.Path) {
		t.Fatalf("path = %q, want an absolute path", root.Path)
	}
}
