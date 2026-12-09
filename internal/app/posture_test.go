package app

import (
	"context"
	"testing"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

type fakeSystem struct {
	state    port.SystemState
	applied  []posture.Step
	restored *port.SystemState
}

func (f *fakeSystem) Observe(_ context.Context) (port.SystemState, error) {
	return f.state, nil
}

func (f *fakeSystem) ApplyStep(_ context.Context, step posture.Step) error {
	f.applied = append(f.applied, step)
	return nil
}

func (f *fakeSystem) Restore(_ context.Context, state port.SystemState) error {
	s := state
	f.restored = &s
	return nil
}

type fakeBackup struct {
	saved map[string]port.SystemState
}

func (f *fakeBackup) SaveBackup(path string, state port.SystemState) error {
	if f.saved == nil {
		f.saved = make(map[string]port.SystemState)
	}
	f.saved[path] = state
	return nil
}

func (f *fakeBackup) LoadBackup(path string) (port.SystemState, error) {
	return f.saved[path], nil
}

func TestPostureApplySavesBackupBeforeMutating(t *testing.T) {
	sys := &fakeSystem{
		state: port.SystemState{
			Timezone:         "Asia/Shanghai",
			AutoTimezone:     true,
			LocationServices: true,
			LocationKnown:    true,
		},
	}
	bak := &fakeBackup{}
	ports := PosturePorts{
		GeoIP: fakeGeoIP{obs: []port.EgressObservation{
			{Source: "ipwho.is", Timezone: "America/Los_Angeles"},
			{Source: "ipapi.co", Timezone: "America/Los_Angeles"},
		}},
		System: sys,
		Backup: bak,
	}
	plan, err := PostureApply(context.Background(), "/tmp/posture.json", ports)
	if err != nil {
		t.Fatalf("PostureApply: %v", err)
	}
	if len(plan.Steps) != 3 || len(sys.applied) != 3 {
		t.Fatalf("expected 3 steps applied, got plan=%d applied=%d", len(plan.Steps), len(sys.applied))
	}
	if saved, ok := bak.saved["/tmp/posture.json"]; !ok || saved.Timezone != "Asia/Shanghai" {
		t.Fatalf("expected backup saved with original timezone, got %+v", bak.saved)
	}

	restored, err := PostureRestore(context.Background(), "/tmp/posture.json", ports)
	if err != nil {
		t.Fatalf("PostureRestore: %v", err)
	}
	if sys.restored == nil || restored.Timezone != "Asia/Shanghai" {
		t.Fatalf("expected restore to Asia/Shanghai, got %+v", sys.restored)
	}
}

func TestPostureApplyNoOpWhenAligned(t *testing.T) {
	sys := &fakeSystem{
		state: port.SystemState{Timezone: "America/Los_Angeles"},
	}
	bak := &fakeBackup{}
	ports := PosturePorts{
		GeoIP: fakeGeoIP{obs: []port.EgressObservation{
			{Source: "ipwho.is", Timezone: "America/Los_Angeles"},
			{Source: "ipapi.co", Timezone: "America/Los_Angeles"},
		}},
		System: sys,
		Backup: bak,
	}
	plan, err := PostureApply(context.Background(), "/tmp/posture.json", ports)
	if err != nil {
		t.Fatalf("PostureApply: %v", err)
	}
	if !plan.Empty() || len(sys.applied) != 0 || len(bak.saved) != 0 {
		t.Fatalf("expected no-op when already aligned")
	}
}
