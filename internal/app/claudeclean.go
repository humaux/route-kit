package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

var (
	ErrClaudeRunning   = errors.New("claudeclean: Claude is running")
	ErrConfirmRequired = errors.New("claudeclean: high-layer steps need the CONFIRM prompt")
	ErrBackupExpired   = errors.New("claudeclean: backup batch is past its retention window")
	ErrBackupMissing   = errors.New("claudeclean: backup batch not found")
)

const (
	DefaultRetainDays = 7
	MinRetainDays     = 1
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
	Mover           port.ClaudeMover
	JSON            port.ClaudeJSONEditor
	Credentials     port.CredentialStore
	CredentialFiles port.ClaudeCredentialFileStore
	Processes       port.ProcessChecker
	Backup          port.ClaudeBackupStore
}

type ClaudeOptions struct {
	Level            claudeclean.Level
	ConfigDir        string
	BackupRoot       string
	RetainDays       int
	Now              time.Time
	Confirm          func(plan claudeclean.Plan) error
	SkipProcessCheck bool
}

type ClaudePlanResult struct {
	Plan              claudeclean.Plan `json:"plan"`
	Purged            []string         `json:"purged"`
	Telemetry         map[string]bool  `json:"telemetry"`
	SkipPromptHistory bool             `json:"skip_prompt_history"`
	CleanupPeriodDays *int             `json:"cleanup_period_days"`
}

type ClaudeApplyResult struct {
	Plan         claudeclean.Plan        `json:"plan"`
	BatchDir     string                  `json:"batch_dir"`
	ProcessCheck string                  `json:"process_check"`
	Done         []port.ClaudeBackupItem `json:"done"`
	Purged       []string                `json:"purged"`
	RetainDays   int                     `json:"retain_days"`
}

type ClaudeRestoreResult struct {
	BatchDir string                  `json:"batch_dir"`
	Restored []port.ClaudeBackupItem `json:"restored"`
	Skipped  []port.ClaudeBackupItem `json:"skipped"`
}

func ClaudePlan(ctx context.Context, ports ClaudePorts, opts ClaudeOptions) (ClaudePlanResult, error) {
	purged, err := purgeExpired(ctx, ports, opts)
	if err != nil {
		return ClaudePlanResult{}, err
	}
	inv, err := ports.Inventory.Scan(ctx)
	if err != nil {
		return ClaudePlanResult{}, err
	}
	plan, err := claudeclean.NewPlan(inv, opts.Level)
	if err != nil {
		return ClaudePlanResult{}, err
	}
	if purged == nil {
		purged = []string{}
	}
	return ClaudePlanResult{
		Plan:              plan,
		Purged:            purged,
		Telemetry:         telemetryState(),
		SkipPromptHistory: os.Getenv("CLAUDE_CODE_SKIP_PROMPT_HISTORY") != "",
		CleanupPeriodDays: settingsCleanupDays(opts.ConfigDir),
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
	result := ClaudeApplyResult{
		Done:   []port.ClaudeBackupItem{},
		Purged: []string{},
	}
	if opts.BackupRoot == "" {
		return result, fmt.Errorf("claudeclean: backup root is required")
	}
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
	result.Purged = planned.Purged
	if planned.Plan.Empty() {
		return result, nil
	}
	if opts.SkipProcessCheck || planned.Plan.RequiresConfirm {
		if opts.Confirm == nil {
			return result, ErrConfirmRequired
		}
		if err := opts.Confirm(planned.Plan); err != nil {
			return result, err
		}
	}

	batch, err := ports.Backup.Create(opts.BackupRoot)
	if err != nil {
		return result, err
	}
	result.BatchDir = batch.Dir
	result.RetainDays = retainDays(opts)
	manifest := port.ClaudeBackupManifest{
		CreatedAt:    batch.CreatedAt,
		RetainDays:   result.RetainDays,
		ProcessCheck: result.ProcessCheck,
		Items:        []port.ClaudeBackupItem{},
	}

	for i, step := range planned.Plan.Steps {
		item, err := applyStep(ctx, ports, batch.Dir, i, step)
		if err != nil {
			_ = ports.Backup.Save(batch.Dir, manifest)
			return result, fmt.Errorf("claudeclean: step %d (%s): %w (completed %d of %d, backup: %s)",
				i+1, step.Action, err, len(result.Done), len(planned.Plan.Steps), batch.Dir)
		}
		manifest.Items = append(manifest.Items, item)
		result.Done = append(result.Done, item)
		if err := ports.Backup.Save(batch.Dir, manifest); err != nil {
			return result, fmt.Errorf("claudeclean: save manifest: %w (backup: %s)", err, batch.Dir)
		}
	}
	return result, nil
}

func applyStep(ctx context.Context, ports ClaudePorts, batchDir string, index int, step claudeclean.Step) (port.ClaudeBackupItem, error) {
	item := port.ClaudeBackupItem{
		Action:   step.Action,
		Path:     step.Path,
		Resolved: step.Resolved,
		Field:    step.Field,
		Bytes:    step.Bytes,
	}
	switch step.Action {
	case claudeclean.ActionMove:
		dst := filepath.Join(batchDir, fmt.Sprintf("%04d-%s", index+1, filepath.Base(step.Resolved)))
		same, err := ports.Mover.SameVolume(filepath.Dir(step.Resolved), batchDir)
		if err != nil {
			return item, err
		}
		if !same {
			free, err := ports.Mover.FreeBytes(batchDir)
			if err != nil {
				return item, err
			}
			if free < step.Bytes {
				return item, fmt.Errorf("%w: need %d bytes, %d available", port.ErrNotEnoughSpace, step.Bytes, free)
			}
		}
		if err := ports.Mover.Move(ctx, step.Resolved, dst); err != nil {
			return item, err
		}
		item.Backup = dst
		return item, nil
	case claudeclean.ActionRemoveJSONField:
		dst := filepath.Join(batchDir, fmt.Sprintf("%04d-%s", index+1, filepath.Base(step.Resolved)))
		if err := ports.JSON.Copy(step.Resolved, dst); err != nil {
			return item, err
		}
		if err := ports.JSON.RemoveFields(step.Resolved, []string{step.Field}); err != nil {
			return item, err
		}
		item.Backup = dst
		return item, nil
	case claudeclean.ActionPruneJSONObject:
		dst := filepath.Join(batchDir, fmt.Sprintf("%04d-%s", index+1, filepath.Base(step.Resolved)))
		if err := ports.JSON.Copy(step.Resolved, dst); err != nil {
			return item, err
		}
		if err := ports.JSON.PruneObject(step.Resolved, step.Field, step.Subfields); err != nil {
			return item, err
		}
		item.Backup = dst
		return item, nil
	case claudeclean.ActionDeleteCredential:
		if step.Kind == claudeclean.KindCredentialFile {
			if ports.CredentialFiles == nil {
				return item, fmt.Errorf("claudeclean: credential files are not supported on this platform")
			}
			if err := ports.CredentialFiles.Delete(step.Resolved); err != nil {
				return item, err
			}
			return item, nil
		}
		if ports.Credentials == nil {
			return item, fmt.Errorf("claudeclean: credentials are not supported on this platform")
		}
		if err := ports.Credentials.Delete(ctx, step.Resolved); err != nil {
			return item, err
		}
		return item, nil
	}
	return item, fmt.Errorf("claudeclean: unknown action %s", step.Action)
}

func ClaudeRestore(ctx context.Context, ports ClaudePorts, batchDir string, now time.Time) (ClaudeRestoreResult, error) {
	result := ClaudeRestoreResult{
		BatchDir: batchDir,
		Restored: []port.ClaudeBackupItem{},
		Skipped:  []port.ClaudeBackupItem{},
	}
	manifest, err := ports.Backup.Load(batchDir)
	if err != nil {
		return result, fmt.Errorf("%w: %s: %v", ErrBackupMissing, batchDir, err)
	}
	days := manifest.RetainDays
	if days < MinRetainDays {
		days = DefaultRetainDays
	}
	if expiry := manifest.CreatedAt.AddDate(0, 0, days); now.After(expiry) {
		return result, fmt.Errorf("%w: created %s, retention %d days (run purge-backup to remove it)",
			ErrBackupExpired, manifest.CreatedAt.UTC().Format(time.RFC3339), days)
	}
	for i := len(manifest.Items) - 1; i >= 0; i-- {
		item := manifest.Items[i]
		switch item.Action {
		case claudeclean.ActionMove:
			if err := ports.Mover.Restore(ctx, item.Backup, item.Resolved); err != nil {
				return result, err
			}
			result.Restored = append(result.Restored, item)
		case claudeclean.ActionRemoveJSONField, claudeclean.ActionPruneJSONObject:
			if err := ports.JSON.Restore(item.Backup, item.Resolved); err != nil {
				return result, err
			}
			result.Restored = append(result.Restored, item)
		case claudeclean.ActionDeleteCredential:
			result.Skipped = append(result.Skipped, item)
		}
	}
	return result, nil
}

func ClaudePurgeBackup(ctx context.Context, ports ClaudePorts, root string, now time.Time) ([]string, error) {
	batches, err := ports.Backup.List(root)
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, batch := range batches {
		manifest, err := ports.Backup.Load(batch.Dir)
		if err != nil {
			continue
		}
		days := manifest.RetainDays
		if days < MinRetainDays {
			days = DefaultRetainDays
		}
		if now.Before(manifest.CreatedAt.AddDate(0, 0, days)) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		if err := ports.Backup.Remove(batch.Dir); err != nil {
			return removed, err
		}
		removed = append(removed, batch.Dir)
	}
	return removed, nil
}

func purgeExpired(ctx context.Context, ports ClaudePorts, opts ClaudeOptions) ([]string, error) {
	if opts.BackupRoot == "" {
		return nil, nil
	}
	return ClaudePurgeBackup(ctx, ports, opts.BackupRoot, opts.Now)
}

func retainDays(opts ClaudeOptions) int {
	if opts.RetainDays < MinRetainDays {
		return DefaultRetainDays
	}
	return opts.RetainDays
}

func telemetryState() map[string]bool {
	out := make(map[string]bool, len(telemetryVars))
	for _, name := range telemetryVars {
		out[name] = os.Getenv(name) != ""
	}
	return out
}

func settingsCleanupDays(configDir string) *int {
	if configDir == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		return nil
	}
	var settings struct {
		CleanupPeriodDays *int `json:"cleanupPeriodDays"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil
	}
	return settings.CleanupPeriodDays
}
