package darwin

import (
	"context"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

func TestApplyAndRestore(t *testing.T) {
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
	if err := a.ApplyStep(context.Background(), posture.Step{Kind: posture.StepDisableLocation}); err == nil {
		t.Fatalf("expected manual guidance error for location on darwin")
	}
	if err := a.Restore(context.Background(), port.SystemState{Timezone: "Asia/Shanghai", AutoTimezone: true}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	want := []string{
		"defaults write /Library/Preferences/com.apple.timezone.auto Active -bool false",
		"systemsetup -settimezone America/Los_Angeles",
		"systemsetup -settimezone Asia/Shanghai",
		"defaults write /Library/Preferences/com.apple.timezone.auto Active -bool true",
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
