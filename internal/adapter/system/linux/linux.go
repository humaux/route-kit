package linux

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
	} else if out, err := a.Run(ctx, "timedatectl", "show", "-p", "Timezone", "--value"); err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			tz = v
		}
	}
	locActive := false
	locKnown := false
	if out, err := a.Run(ctx, "systemctl", "is-active", "geoclue"); err == nil {
		locKnown = true
		locActive = strings.TrimSpace(string(out)) == "active"
	}
	return port.SystemState{
		Timezone:         tz,
		AutoTimezone:     false,
		LocationServices: locActive,
		LocationKnown:    locKnown,
	}, nil
}

func (a *Adapter) ApplyStep(ctx context.Context, step posture.Step) error {
	switch step.Kind {
	case posture.StepDisableAutoTimezone:
		return nil
	case posture.StepSetTimezone:
		_, err := a.Run(ctx, "timedatectl", "set-timezone", step.To)
		return err
	case posture.StepDisableLocation:
		_, err := a.Run(ctx, "systemctl", "disable", "--now", "geoclue")
		return err
	}
	return fmt.Errorf("linux: unsupported step %s", step.Kind)
}

func (a *Adapter) Restore(ctx context.Context, state port.SystemState) error {
	if state.Timezone != "" {
		if _, err := a.Run(ctx, "timedatectl", "set-timezone", state.Timezone); err != nil {
			return err
		}
	}
	if state.LocationServices {
		_, err := a.Run(ctx, "systemctl", "enable", "--now", "geoclue")
		return err
	}
	return nil
}

func (a *Adapter) ReadLocation(ctx context.Context) port.LocationStatus {
	out, err := a.Run(ctx, "systemctl", "is-active", "geoclue")
	val := strings.TrimSpace(string(out))
	switch val {
	case "active":
		return port.LocationStatus{Known: true, Enabled: true, Note: "geoclue active"}
	case "inactive", "failed", "deactivating":
		return port.LocationStatus{Known: true, Enabled: false, Note: "geoclue " + val}
	default:
		if err != nil {
			return port.LocationStatus{Known: false, Enabled: false, Note: "geoclue status unknown"}
		}
		return port.LocationStatus{Known: false, Enabled: false, Note: "geoclue " + val}
	}
}
