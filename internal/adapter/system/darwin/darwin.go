package darwin

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

type Adapter struct {
	Run       Runner
	ConfigDir string
}

func New() *Adapter {
	return &Adapter{
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
}

func (a *Adapter) Observe(ctx context.Context) (port.SystemState, error) {
	tz := time.Now().Location().String()
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		const marker = "zoneinfo/"
		if idx := strings.Index(target, marker); idx >= 0 {
			tz = target[idx+len(marker):]
		}
	}
	autoTZ := false
	if out, err := a.Run(ctx, "defaults", "read", "/Library/Preferences/com.apple.timezone.auto", "Active"); err == nil {
		autoTZ = strings.TrimSpace(string(out)) == "1"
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
		_, err := a.Run(ctx, "defaults", "write", "/Library/Preferences/com.apple.timezone.auto", "Active", "-bool", "false")
		return err
	case posture.StepSetTimezone:
		_, err := a.Run(ctx, "systemsetup", "-settimezone", step.To)
		return err
	case posture.StepDisableLocation:
		return fmt.Errorf("darwin: disable Location Services manually in System Settings (Privacy & Security -> Location Services)")
	}
	return fmt.Errorf("darwin: unsupported step %s", step.Kind)
}

func (a *Adapter) Restore(ctx context.Context, state port.SystemState) error {
	if state.Timezone != "" {
		if _, err := a.Run(ctx, "systemsetup", "-settimezone", state.Timezone); err != nil {
			return err
		}
	}
	val := "false"
	if state.AutoTimezone {
		val = "true"
	}
	_, err := a.Run(ctx, "defaults", "write", "/Library/Preferences/com.apple.timezone.auto", "Active", "-bool", val)
	return err
}

func (a *Adapter) ReadLocation(_ context.Context) port.LocationStatus {
	return port.LocationStatus{
		Known:   false,
		Enabled: false,
		Note:    "unknown; check System Settings -> Privacy & Security -> Location Services",
	}
}
