package windows

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

type Adapter struct {
	Run Runner
}

func New() *Adapter {
	return &Adapter{
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
}

func (a *Adapter) Observe(ctx context.Context) (port.SystemState, error) {
	tz := ""
	if out, err := a.Run(ctx, "tzutil", "/g"); err == nil {
		tz = strings.TrimSpace(string(out))
	}
	autoTZ := false
	if out, err := a.Run(ctx, "sc", "query", "tzautoupdate"); err == nil {
		autoTZ = strings.Contains(string(out), "RUNNING")
	}
	return port.SystemState{
		Timezone:         tz,
		AutoTimezone:     autoTZ,
		LocationServices: false,
		LocationKnown:    false,
	}, nil
}

func (a *Adapter) ApplyStep(ctx context.Context, step posture.Step) error {
	switch step.Kind {
	case posture.StepDisableAutoTimezone:
		_, err := a.Run(ctx, "sc", "config", "tzautoupdate", "start=", "disabled")
		return err
	case posture.StepSetTimezone:
		_, err := a.Run(ctx, "tzutil", "/s", step.To)
		return err
	case posture.StepDisableLocation:
		_, err := a.Run(ctx, "reg", "add", `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location`, "/v", "Value", "/t", "REG_SZ", "/d", "Deny", "/f")
		return err
	}
	return fmt.Errorf("windows: unsupported step %s", step.Kind)
}

func (a *Adapter) Restore(ctx context.Context, state port.SystemState) error {
	if state.Timezone != "" {
		if _, err := a.Run(ctx, "tzutil", "/s", state.Timezone); err != nil {
			return err
		}
	}
	if state.AutoTimezone {
		_, err := a.Run(ctx, "sc", "config", "tzautoupdate", "start=", "demand")
		return err
	}
	return nil
}
