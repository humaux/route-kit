package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

var (
	ErrClaudeRunning   = errors.New("claudeclean: Claude is running")
	ErrConfirmRequired = errors.New("claudeclean: every layer needs the CONFIRM prompt")
	errCredentialFiles = errors.New("credential files are not supported on this platform")
)

var telemetryVars = []string{
	"DISABLE_TELEMETRY",
	"DISABLE_ERROR_REPORTING",
	"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
	"CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY",
	"DISABLE_FEEDBACK_COMMAND",
}

type ClaudePorts struct {
	Inventory       port.ClaudeInventory
	Remover         port.ClaudeRemover
	JSON            port.ClaudeJSONEditor
	Credentials     port.CredentialStore
	CredentialFiles port.ClaudeCredentialFileStore
	Processes       port.ProcessChecker
}

type ClaudeOptions struct {
	Level            claudeclean.Level
	ConfigDir        string
	Confirm          func(plan claudeclean.Plan) error
	SkipProcessCheck bool
}

type ClaudePlanResult struct {
	Plan                            claudeclean.Plan `json:"plan"`
	Telemetry                       map[string]bool  `json:"telemetry"`
	SkipPromptHistory               bool             `json:"skip_prompt_history"`
	CleanupPeriodDays               *int             `json:"cleanup_period_days"`
	DesktopSessionCleanupPeriodDays *int             `json:"desktop_session_cleanup_period_days"`
	SettingsUnavailable             bool             `json:"-"`
}

type ClaudeApplyResult struct {
	Plan         claudeclean.Plan    `json:"plan"`
	ProcessCheck string              `json:"process_check"`
	Deleted      []claudeclean.Step  `json:"deleted"`
	DeletedBytes int64               `json:"deleted_bytes"`
	Failure      *ClaudeApplyFailure `json:"failure,omitempty"`
}

type ClaudeApplyFailure struct {
	Step       claudeclean.Step   `json:"step"`
	Unexecuted []claudeclean.Step `json:"unexecuted"`
}

func ClaudePlan(ctx context.Context, ports ClaudePorts, opts ClaudeOptions) (ClaudePlanResult, error) {
	inv, err := ports.Inventory.Scan(ctx)
	if err != nil {
		return ClaudePlanResult{}, err
	}
	plan, err := claudeclean.NewPlan(inv, opts.Level)
	if err != nil {
		return ClaudePlanResult{}, err
	}
	cleanup, desktop, unavailable := settingsCleanupDays(opts.ConfigDir)
	if unavailable {
		warning := "settings.json is unreadable or invalid. cleanupPeriodDays and desktopSessionCleanupPeriodDays are unknown."
		if cleanup != nil {
			warning = "settings.json contains an invalid desktopSessionCleanupPeriodDays. Its value is unknown."
		} else if desktop != nil {
			warning = "settings.json contains an invalid cleanupPeriodDays. Its value is unknown."
		}
		plan.Warnings = append(plan.Warnings, warning)
	}
	return ClaudePlanResult{
		Plan:                            plan,
		Telemetry:                       telemetryState(),
		SkipPromptHistory:               os.Getenv("CLAUDE_CODE_SKIP_PROMPT_HISTORY") != "",
		CleanupPeriodDays:               cleanup,
		DesktopSessionCleanupPeriodDays: desktop,
		SettingsUnavailable:             unavailable,
	}, nil
}

func processCheck(ctx context.Context, ports ClaudePorts, opts ClaudeOptions) (port.ProcessCheck, error) {
	if opts.SkipProcessCheck {
		return port.ProcessCheck{Method: "skipped"}, nil
	}
	check, err := ports.Processes.Check(ctx)
	if err != nil {
		return port.ProcessCheck{}, fmt.Errorf("claudeclean: process check: %w", err)
	}
	return check, nil
}

func ClaudeApply(ctx context.Context, ports ClaudePorts, opts ClaudeOptions) (ClaudeApplyResult, error) {
	result := ClaudeApplyResult{Deleted: []claudeclean.Step{}}
	check, err := processCheck(ctx, ports, opts)
	if err != nil {
		return result, err
	}
	result.ProcessCheck = check.Method
	if len(check.Running) > 0 {
		return result, fmt.Errorf("%w: %v", ErrClaudeRunning, check.Running)
	}
	planned, err := ClaudePlan(ctx, ports, opts)
	if err != nil {
		return result, err
	}
	result.Plan = planned.Plan
	if planned.Plan.Empty() {
		return result, nil
	}
	if opts.Confirm == nil {
		return result, ErrConfirmRequired
	}
	if err := opts.Confirm(planned.Plan); err != nil {
		return result, err
	}
	for i, step := range planned.Plan.Steps {
		if err := applyStep(ctx, ports, step); err != nil {
			result.Failure = &ClaudeApplyFailure{Step: step, Unexecuted: planned.Plan.Steps[i+1:]}
			// Adapter errors can contain credential tool output or configuration contents.
			reason := "operation failed"
			if errors.Is(err, errCredentialFiles) {
				reason = errCredentialFiles.Error()
			}
			return result, fmt.Errorf("step %d (%s): %s", i+1, step.Action, reason)
		}
		result.Deleted = append(result.Deleted, step)
		result.DeletedBytes += step.Bytes
	}
	return result, nil
}

func applyStep(ctx context.Context, ports ClaudePorts, step claudeclean.Step) error {
	switch step.Action {
	case claudeclean.ActionDelete:
		if ports.Remover == nil {
			return fmt.Errorf("claudeclean: no file remover")
		}
		return ports.Remover.Delete(ctx, step)
	case claudeclean.ActionRemoveJSONField:
		return ports.JSON.RemoveFields(step.Resolved, []string{step.Field})
	case claudeclean.ActionPruneJSONObject:
		return ports.JSON.PruneObject(step.Resolved, step.Field, step.Subfields)
	case claudeclean.ActionDeleteCredential:
		if step.Kind == claudeclean.KindCredentialFile {
			if ports.CredentialFiles == nil {
				return errCredentialFiles
			}
			return ports.CredentialFiles.Delete(step.Resolved)
		}
		if ports.Credentials == nil {
			return fmt.Errorf("claudeclean: credentials are not supported on this platform")
		}
		return ports.Credentials.Delete(ctx, step.Resolved)
	}
	return fmt.Errorf("claudeclean: unknown action %s", step.Action)
}

func telemetryState() map[string]bool {
	out := make(map[string]bool, len(telemetryVars))
	for _, name := range telemetryVars {
		out[name] = os.Getenv(name) != ""
	}
	return out
}

func settingsCleanupDays(configDir string) (cleanup, desktop *int, unavailable bool) {
	if configDir == "" {
		return nil, nil, false
	}
	raw, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		return nil, nil, !errors.Is(err, os.ErrNotExist)
	}
	var settings *struct {
		CleanupPeriodDays               json.RawMessage `json:"cleanupPeriodDays"`
		DesktopSessionCleanupPeriodDays json.RawMessage `json:"desktopSessionCleanupPeriodDays"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil || settings == nil {
		return nil, nil, true
	}
	// An omitted key uses the client default. An explicit null is not a day count.
	parseDays := func(value json.RawMessage) (*int, bool) {
		if value == nil {
			return nil, true
		}
		var days *int
		if err := json.Unmarshal(value, &days); err != nil || days == nil {
			return nil, false
		}
		return days, true
	}
	cleanup, cleanupOK := parseDays(settings.CleanupPeriodDays)
	desktop, desktopOK := parseDays(settings.DesktopSessionCleanupPeriodDays)
	return cleanup, desktop, !cleanupOK || !desktopOK
}
