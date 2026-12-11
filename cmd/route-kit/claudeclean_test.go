package main

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
)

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
