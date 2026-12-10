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

const consentLocationKey = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location`

const (
	errServiceNotStarted     = "1062"
	errServiceAlreadyRunning = "1056"
)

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
		raw := strings.TrimSpace(string(out))
		if iana, ok := WindowsToIANA(raw); ok {
			tz = iana
		} else {
			tz = raw
		}
	}
	autoTZ := false
	if out, err := a.Run(ctx, "sc", "query", "tzautoupdate"); err == nil {
		autoTZ = strings.Contains(string(out), "RUNNING")
	}
	loc := a.ReadLocation(ctx)
	return port.SystemState{
		Timezone:         tz,
		AutoTimezone:     autoTZ,
		LocationServices: loc.Enabled,
		LocationKnown:    loc.Known,
	}, nil
}

func (a *Adapter) ApplyStep(ctx context.Context, step posture.Step) error {
	switch step.Kind {
	case posture.StepDisableAutoTimezone:
		if _, err := a.Run(ctx, "sc", "config", "tzautoupdate", "start=", "disabled"); err != nil {
			return err
		}
		if out, err := a.Run(ctx, "sc", "stop", "tzautoupdate"); err != nil && !strings.Contains(string(out), errServiceNotStarted) {
			return err
		}
		return nil
	case posture.StepSetTimezone:
		winTZ, ok := IANAToWindows(step.To)
		if !ok {
			return fmt.Errorf("windows: no CLDR mapping for IANA timezone %q", step.To)
		}
		_, err := a.Run(ctx, "tzutil", "/s", winTZ)
		return err
	case posture.StepDisableLocation:
		_, err := a.Run(ctx, "reg", "add", consentLocationKey, "/v", "Value", "/t", "REG_SZ", "/d", "Deny", "/f")
		return err
	}
	return fmt.Errorf("windows: unsupported step %s", step.Kind)
}

func (a *Adapter) Restore(ctx context.Context, state port.SystemState) error {
	if state.Timezone != "" {
		target := state.Timezone
		if winTZ, ok := IANAToWindows(state.Timezone); ok {
			target = winTZ
		}
		if _, err := a.Run(ctx, "tzutil", "/s", target); err != nil {
			return err
		}
	}
	if state.AutoTimezone {
		if _, err := a.Run(ctx, "sc", "config", "tzautoupdate", "start=", "demand"); err != nil {
			return err
		}
		if out, err := a.Run(ctx, "sc", "start", "tzautoupdate"); err != nil && !strings.Contains(string(out), errServiceAlreadyRunning) {
			return err
		}
	}
	if state.LocationServices {
		if _, err := a.Run(ctx, "reg", "add", consentLocationKey, "/v", "Value", "/t", "REG_SZ", "/d", "Allow", "/f"); err != nil {
			return err
		}
	}
	return nil
}

func (a *Adapter) ReadLocation(ctx context.Context) port.LocationStatus {
	out, err := a.Run(ctx, "reg", "query", consentLocationKey, "/v", "Value")
	if err != nil {
		return port.LocationStatus{Known: false, Enabled: false, Note: "registry query failed"}
	}
	text := string(out)
	if strings.Contains(text, "Allow") {
		return port.LocationStatus{Known: true, Enabled: true, Note: "ConsentStore location=Allow"}
	}
	if strings.Contains(text, "Deny") {
		return port.LocationStatus{Known: true, Enabled: false, Note: "ConsentStore location=Deny"}
	}
	return port.LocationStatus{Known: false, Enabled: false, Note: "ConsentStore location value unknown"}
}
