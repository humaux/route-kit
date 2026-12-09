package windows

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

func TestObserveMapsWindowsTimezoneToIANA(t *testing.T) {
	a := &Adapter{
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "tzutil" {
				return []byte("Tokyo Standard Time\r\n"), nil
			}
			return []byte("STATE : 4 RUNNING"), nil
		},
	}
	got, err := a.Observe(context.Background())
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if got.Timezone != "Asia/Tokyo" || !got.AutoTimezone {
		t.Fatalf("unexpected state: %+v", got)
	}
}

func TestObserveStripsDSTOffSuffix(t *testing.T) {
	a := &Adapter{
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "tzutil" {
				return []byte("China Standard Time_dstoff"), nil
			}
			return []byte("STATE : 1 STOPPED"), nil
		},
	}
	got, err := a.Observe(context.Background())
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if got.Timezone != "Asia/Shanghai" || got.AutoTimezone {
		t.Fatalf("unexpected state: %+v", got)
	}
}

func TestApplyAndRestoreWithCLDRMap(t *testing.T) {
	var calls []string
	a := &Adapter{
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil, nil
		},
	}
	if err := a.ApplyStep(context.Background(), posture.Step{Kind: posture.StepDisableAutoTimezone}); err != nil {
		t.Fatalf("disable auto-tz: %v", err)
	}
	if err := a.ApplyStep(context.Background(), posture.Step{Kind: posture.StepSetTimezone, To: "America/Los_Angeles"}); err != nil {
		t.Fatalf("set tz: %v", err)
	}
	if err := a.ApplyStep(context.Background(), posture.Step{Kind: posture.StepSetTimezone, To: "Mars/Olympus"}); err == nil {
		t.Fatalf("expected error for unmapped IANA timezone")
	}
	if err := a.Restore(context.Background(), port.SystemState{Timezone: "Asia/Shanghai", AutoTimezone: true}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	want := []string{
		"sc config tzautoupdate start= disabled",
		"sc stop tzautoupdate",
		"tzutil /s Pacific Standard Time",
		"tzutil /s China Standard Time",
		"sc config tzautoupdate start= demand",
		"sc start tzautoupdate",
	}
	if len(calls) != len(want) {
		t.Fatalf("got %d calls (%v), want %d", len(calls), calls, len(want))
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("call[%d] = %q, want %q", i, calls[i], want[i])
		}
	}
}

func TestDisableAutoTimezoneToleratesStoppedService(t *testing.T) {
	a := &Adapter{
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "sc" && len(args) > 0 && args[0] == "stop" {
				return []byte("[SC] ControlService FAILED 1062:\r\n\r\nThe service has not been started."), errors.New("exit status 1062")
			}
			return nil, nil
		},
	}
	if err := a.ApplyStep(context.Background(), posture.Step{Kind: posture.StepDisableAutoTimezone}); err != nil {
		t.Fatalf("already-stopped service must not be an error: %v", err)
	}
}

func TestRestoreToleratesRunningService(t *testing.T) {
	a := &Adapter{
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "sc" && len(args) > 0 && args[0] == "start" {
				return []byte("[SC] StartService FAILED 1056:"), errors.New("exit status 1056")
			}
			return nil, nil
		},
	}
	if err := a.Restore(context.Background(), port.SystemState{AutoTimezone: true}); err != nil {
		t.Fatalf("already-running service must not be an error: %v", err)
	}
}

func TestObserveReadsLocationConsent(t *testing.T) {
	cases := []struct {
		name      string
		output    string
		wantOn    bool
		wantKnown bool
	}{
		{name: "allow", output: "    Value    REG_SZ    Allow", wantOn: true, wantKnown: true},
		{name: "deny", output: "    Value    REG_SZ    Deny", wantOn: false, wantKnown: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Adapter{
				Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
					if name == "reg" {
						return []byte(tc.output), nil
					}
					return []byte("Tokyo Standard Time"), nil
				},
			}
			got, err := a.Observe(context.Background())
			if err != nil {
				t.Fatalf("Observe: %v", err)
			}
			if got.LocationServices != tc.wantOn || got.LocationKnown != tc.wantKnown {
				t.Fatalf("location = on:%v known:%v, want on:%v known:%v", got.LocationServices, got.LocationKnown, tc.wantOn, tc.wantKnown)
			}
		})
	}
}

func TestRestoreWritesLocationAllowBack(t *testing.T) {
	var calls []string
	a := &Adapter{
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil, nil
		},
	}
	if err := a.Restore(context.Background(), port.SystemState{LocationServices: true, LocationKnown: true}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "reg add ") || !strings.HasSuffix(calls[0], "/d Allow /f") {
		t.Fatalf("restore calls = %v, want one reg add ... /d Allow /f", calls)
	}
}
