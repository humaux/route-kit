package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

var ErrBackupExists = errors.New("posture: backup already exists")

type PosturePorts struct {
	GeoIP  port.GeoIPClient
	System port.SystemAdapter
	Backup port.BackupStore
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
	plan, state, err := PosturePlan(ctx, ports)
	if err != nil {
		return posture.Plan{}, err
	}
	if plan.Empty() {
		return plan, nil
	}
	if !force {
		exists, err := ports.Backup.BackupExists(backupPath)
		if err != nil {
			return plan, fmt.Errorf("posture: backup check: %w", err)
		}
		if exists {
			return plan, fmt.Errorf("%w: %s (run restore first, or pass --force to overwrite)", ErrBackupExists, backupPath)
		}
	}
	if err := ports.Backup.SaveBackup(backupPath, state); err != nil {
		return plan, fmt.Errorf("posture: backup: %w", err)
	}
	for _, step := range plan.Steps {
		if err := ports.System.ApplyStep(ctx, step); err != nil {
			return plan, fmt.Errorf("posture: step %s: %w", step.Kind, err)
		}
	}
	return plan, nil
}

func PostureRestore(ctx context.Context, backupPath string, ports PosturePorts) (port.SystemState, error) {
	state, err := ports.Backup.LoadBackup(backupPath)
	if err != nil {
		return port.SystemState{}, fmt.Errorf("posture: load backup: %w", err)
	}
	if err := ports.System.Restore(ctx, state); err != nil {
		return state, fmt.Errorf("posture: restore: %w", err)
	}
	return state, nil
}
