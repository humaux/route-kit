package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/app"
	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

func TestClaudeConfirmRejectsNullDevice(t *testing.T) {
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close() }()
	stderr, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stderr.Close() }()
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
	if err := claudeConfirm(true, false)(claudeclean.Plan{}); err != nil {
		t.Fatalf("explicit --yes with the null device: %v", err)
	}
	if info, err := stderr.Stat(); err != nil || info.Size() != 0 {
		t.Fatalf("null device wrote a confirmation prompt: stat = %v, err = %v", info, err)
	}
}

type claudeInputFunc func([]byte) (int, error)

func (f claudeInputFunc) Read(p []byte) (int, error) { return f(p) }

func TestClaudeConfirmShowsScanWarningsBeforeProceeding(t *testing.T) {
	plan := claudeclean.Plan{Warnings: []string{"settings backup left alone", "unverified directory"}}
	for _, terminal := range []bool{true, false} {
		var stderr bytes.Buffer
		if err := confirmClaude(plan, strings.NewReader("CONFIRM\n"), &stderr, terminal, true, false); err != nil {
			t.Fatal(err)
		}
		before, _, prompted := strings.Cut(stderr.String(), "type CONFIRM")
		if prompted != terminal {
			t.Errorf("terminal = %v, prompted = %v", terminal, prompted)
		}
		for _, warning := range plan.Warnings {
			if !strings.Contains(before, warning) {
				t.Errorf("terminal = %v, missing warning before execution: %q", terminal, warning)
			}
		}
	}
}

func TestClaudeConfirmTerminalPolicy(t *testing.T) {
	for _, tc := range []struct {
		name                string
		input               string
		terminal, yes, skip bool
		accept              bool
	}{
		{name: "interactive yes rejects cancel", input: "cancel\n", terminal: true, yes: true},
		{name: "interactive yes accepts exact", input: "CONFIRM\n", terminal: true, yes: true, accept: true},
		{name: "interactive rejects lower case", input: "confirm\n", terminal: true},
		{name: "interactive rejects leading space", input: " CONFIRM\n", terminal: true},
		{name: "interactive rejects extra CR", input: "CONFIRM\r\r\n", terminal: true},
		{name: "interactive rejects EOF", terminal: true, yes: true},
		{name: "interactive rejects incomplete confirmation", input: "CONFIRM", terminal: true, yes: true},
		{name: "skip accepts terminal CRLF", input: "CONFIRM\r\n", terminal: true, skip: true, accept: true},
		{name: "skip rejects redirected input", input: "CONFIRM\n", skip: true},
		{name: "nonterminal without yes rejects confirmation", input: "CONFIRM\n"},
		{name: "nonterminal with explicit yes", yes: true, accept: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := claudeclean.Plan{
				Irreversible: true,
				TotalBytes:   24,
				Steps: []claudeclean.Step{{
					Path: "fixture.json", Field: "projects", Subfields: []string{"mcpServers"},
					Level: claudeclean.LevelMedium, Kind: claudeclean.KindJSONSubfield,
					Action: claudeclean.ActionPruneJSONObject, Bytes: 24,
				}},
			}
			var stderr bytes.Buffer
			input := strings.NewReader(tc.input)
			stdin := claudeInputFunc(func(p []byte) (int, error) {
				if !tc.terminal {
					t.Fatal("read non-terminal confirmation input")
				}
				for _, want := range []string{"cannot be undone", "medium", "24 B", "fixture.json → projects", "keep subkeys: mcpServers", "type CONFIRM"} {
					if !strings.Contains(stderr.String(), want) {
						t.Errorf("before first read, preview missing %q", want)
					}
				}
				return input.Read(p)
			})
			err := confirmClaude(plan, stdin, &stderr, tc.terminal, tc.yes, tc.skip)
			if tc.accept && err != nil || !tc.accept && !errors.Is(err, app.ErrConfirmRequired) {
				t.Fatalf("confirm for accept = %v returned %v", tc.accept, err)
			}
			if tc.terminal && tc.skip && !strings.Contains(stderr.String(), "process check: skipped") {
				t.Fatal("missing skipped process check warning")
			}
			if !tc.terminal && stderr.Len() != 0 {
				t.Fatal("printed a terminal prompt for redirected input")
			}
		})
	}
}

func TestClaudeApplyGuidedOnly(t *testing.T) {
	plan := claudeclean.Plan{Guided: []claudeclean.GuidedStep{
		{Browser: "Chrome", Profile: "Default", SettingsURL: "chrome://settings/content/all", Domains: []string{"claude.ai"}},
		{Browser: "Safari", Profile: "Work", MenuPath: "Safari > Settings", Domains: []string{"claude.ai"}},
	}}
	var prompt, output bytes.Buffer
	if err := confirmClaude(plan, strings.NewReader("CONFIRM\n"), &prompt, true, true, false); err != nil {
		t.Fatal(err)
	}
	before, _, found := strings.Cut(prompt.String(), "type CONFIRM")
	if !found {
		t.Fatal("missing terminal confirmation")
	}
	printClaudeApply(&output, app.ClaudeApplyResult{Plan: plan, ProcessCheck: "ps"})
	for name, text := range map[string]string{"before confirmation": before, "after apply": output.String()} {
		for _, want := range []string{"still to do by hand", "Chrome Default", "chrome://settings/content/all", "Safari Work", "Safari > Settings", "sign out at claude.ai"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %q", name, want)
			}
		}
		if strings.Contains(text, "nothing to clean") || strings.Contains(text, "deleted ") || strings.Contains(text, "no restore") {
			t.Errorf("%s: misleading deletion summary: %s", name, text)
		}
	}
}

func TestReportClaudeApplyFailure(t *testing.T) {
	steps := []claudeclean.Step{
		{Path: "fixture-cache", Level: claudeclean.LevelLow, Action: claudeclean.ActionDelete, Bytes: 12},
		{Path: "fixture.json", Field: "projects", Subfields: []string{"mcpServers"}, Level: claudeclean.LevelMedium,
			Action: claudeclean.ActionPruneJSONObject},
		{Path: "fixture-log", Level: claudeclean.LevelHigh, Action: claudeclean.ActionDelete, Bytes: 20},
	}
	const jsonTarget = "fixture.json → projects (keep subkeys: mcpServers)"
	const failed = "failed (the step may have made partial changes):"
	for _, tc := range []struct {
		name      string
		index     int
		wantText  []string
		completed []string
		remaining []string
	}{
		{"first", 0, []string{"completed (0 item(s), cannot be restored):", failed, "fixture-cache",
			"unexecuted (2 item(s)):", jsonTarget, "fixture-log"}, nil, []string{"fixture.json", "fixture-log"}},
		{"middle", 1, []string{"completed (1 item(s), cannot be restored):", "fixture-cache", failed, jsonTarget,
			"unexecuted (1 item(s)):", "fixture-log"}, []string{"fixture-cache"}, []string{"fixture-log"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := app.ClaudeApplyResult{
				Plan:         claudeclean.Plan{Steps: steps},
				ProcessCheck: "ps",
				Deleted:      steps[:tc.index],
				Failure:      &app.ClaudeApplyFailure{Step: steps[tc.index], Unexecuted: steps[tc.index+1:]},
			}
			err := errors.New("operation failed")
			var stdout, stderr bytes.Buffer
			if status := reportClaudeApply(&stdout, &stderr, false, result, err); status != 1 || stdout.Len() != 0 {
				t.Fatalf("text exit status = %d, stdout = %q", status, stdout.String())
			}
			body := stderr.String()
			for _, want := range tc.wantText {
				_, after, found := strings.Cut(body, want)
				if !found {
					t.Fatalf("missing or out of order: %q in %q", want, stderr.String())
				}
				body = after
			}
			stderr.Reset()
			if status := reportClaudeApply(&stdout, &stderr, true, result, err); status != 1 {
				t.Fatalf("JSON exit status = %d", status)
			}
			var report struct {
				Deleted []struct{ Path string }
				Failure *struct {
					Step       struct{ Path, Field string }
					Unexecuted []struct{ Path string }
				}
			}
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("stdout must contain a single JSON document: %v", err)
			}
			if report.Failure == nil || report.Failure.Step.Path != steps[tc.index].Path ||
				report.Failure.Step.Field != steps[tc.index].Field {
				t.Fatalf("incorrect failed step in %s", stdout.String())
			}
			var completed, remaining []string
			for _, step := range report.Deleted {
				completed = append(completed, step.Path)
			}
			for _, step := range report.Failure.Unexecuted {
				remaining = append(remaining, step.Path)
			}
			if !slices.Equal(completed, tc.completed) || !slices.Equal(remaining, tc.remaining) {
				t.Fatalf("incorrect failure partitions in %s", stdout.String())
			}
			if !strings.Contains(stderr.String(), err.Error()) {
				t.Fatalf("stderr = %q, want the failure diagnostic", stderr.String())
			}
		})
	}
}

func TestReportClaudeApplyRejectionIsNotPartialExecution(t *testing.T) {
	for _, cause := range []error{app.ErrConfirmRequired, port.ErrProcessCheckUnavailable} {
		var stdout, stderr bytes.Buffer
		result := app.ClaudeApplyResult{Plan: claudeclean.Plan{Steps: []claudeclean.Step{{Path: "fixture-cache"}}}}
		if status := reportClaudeApply(&stdout, &stderr, true, result, cause); status != 1 ||
			stdout.Len() != 0 || strings.Contains(stderr.String(), "unexecuted") {
			t.Fatalf("exit status = %d, stdout = %q, stderr = %q", status, stdout.String(), stderr.String())
		}
	}
}

func TestClaudeVerbosePlanIdentifiesPreservedJSONSubkeys(t *testing.T) {
	output, err := os.CreateTemp(t.TempDir(), "plan")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = output.Close() }()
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
