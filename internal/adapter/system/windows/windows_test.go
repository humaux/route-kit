package windows

import (
	"context"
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
		"tzutil /s Pacific Standard Time",
		"tzutil /s China Standard Time",
		"sc config tzautoupdate start= demand",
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
