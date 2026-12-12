package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

var ErrBackupExists = errors.New("posture: backup already exists")

type PosturePorts struct {
	GeoIP    port.GeoIPClient
	System   port.SystemAdapter
	Backup   port.BackupStore
	Progress port.PostureProgress
}

func PosturePlan(ctx context.Context, ports PosturePorts) (posture.Plan, port.SystemState, error) {
	obs, err := ports.GeoIP.Lookup(ctx)
	if err != nil {
		return posture.Plan{}, port.SystemState{}, fmt.Errorf("posture: geoip: %w", err)
	}
	zones := make([]string, 0, len(obs))
	for _, o := range obs {
		zones = append(zones, o.Timezone)
	}
	state, err := ports.System.Observe(ctx)
	if err != nil {
		return posture.Plan{}, port.SystemState{}, fmt.Errorf("posture: observe: %w", err)
	}
	plan, err := posture.NewPlan(posture.Observation{
		EgressZones:      zones,
		SystemZone:       state.Timezone,
		AutoTimezone:     state.AutoTimezone,
		LocationServices: state.LocationServices,
	})
	if err != nil {
		return posture.Plan{}, state, err
	}
	return plan, state, nil
}

func PostureApply(ctx context.Context, backupPath string, force bool, ports PosturePorts) (posture.Plan, error) {
	// Bound external work without charging the user's confirmation time to either phase.
	const phaseTimeout = 30 * time.Second
	planCtx, cancelPlan := context.WithTimeout(ctx, phaseTimeout)
	plan, state, err := PosturePlan(planCtx, ports)
	cancelPlan()
	if err != nil {
		return posture.Plan{}, err
	}
	if plan.Empty() {
		return plan, nil
	}
	if strings.TrimSpace(state.Timezone) == "" {
		return plan, errors.New("posture: cannot back up an unknown system timezone")
	}
	if ports.Progress == nil {
		return plan, errors.New("posture: confirmation required")
	}
	if err := ports.Progress.Confirm(plan); err != nil {
		return plan, err
	}
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	ctx, cancel := context.WithTimeout(ctx, phaseTimeout)
	defer cancel()
	// A prompt can stay open while someone changes the settings we would back up.
	current, err := ports.System.Observe(ctx)
	if err != nil {
		return plan, fmt.Errorf("posture: recheck settings: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	if current != state {
		return plan, errors.New("posture: settings changed during confirmation, review a new plan")
	}
	if err := ports.Backup.SaveBackup(backupPath, state, force); err != nil {
		if !force && errors.Is(err, fs.ErrExist) {
			return plan, fmt.Errorf("%w: %s (run restore first, or pass --force to overwrite): %w", ErrBackupExists, backupPath, err)
		}
		return plan, fmt.Errorf("posture: backup: %w", err)
	}
	for _, step := range plan.Steps {
		stepErr := ports.System.ApplyStep(ctx, step)
		if err := ports.Progress.ReportStep(step, stepErr); err != nil {
			return plan, errors.Join(stepErr, fmt.Errorf("posture: log %s: %w", step.Kind, err))
		}
		if stepErr != nil {
			return plan, fmt.Errorf("posture: step %s: %w", step.Kind, stepErr)
		}
	}
	return plan, nil
}

func PostureRestore(ctx context.Context, backupPath string, ports PosturePorts) (port.SystemState, error) {
	state, err := ports.Backup.LoadBackup(backupPath)
	if err != nil {
		return port.SystemState{}, fmt.Errorf("posture: load backup: %w", err)
	}
	if strings.TrimSpace(state.Timezone) == "" {
		return port.SystemState{}, errors.New("posture: load backup: missing timezone")
	}
	if err := ports.System.Restore(ctx, state); err != nil {
		return state, fmt.Errorf("posture: restore: %w", err)
	}
	return state, nil
}
