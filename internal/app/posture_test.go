package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/humaux/route-kit/internal/adapter/fs"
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

func (f *fakeBackup) SaveBackup(path string, state port.SystemState, force bool) error {
	if _, ok := f.saved[path]; ok && !force {
		return os.ErrExist
	}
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
	plan, err := PostureApply(context.Background(), "/tmp/posture.json", false, ports)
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
	plan, err := PostureApply(context.Background(), "/tmp/posture.json", false, ports)
	if err != nil {
		t.Fatalf("PostureApply: %v", err)
	}
	if !plan.Empty() || len(sys.applied) != 0 || len(bak.saved) != 0 {
		t.Fatalf("expected no-op when already aligned")
	}
}

func TestPostureApplyRefusesExistingBackupUnlessForced(t *testing.T) {
	sys := &fakeSystem{state: port.SystemState{Timezone: "Asia/Shanghai"}}
	bak := &fakeBackup{saved: map[string]port.SystemState{
		"/tmp/posture.json": {Timezone: "Europe/Berlin"},
	}}
	ports := PosturePorts{
		GeoIP: fakeGeoIP{obs: []port.EgressObservation{
			{Source: "ipwho.is", Timezone: "America/Los_Angeles"},
			{Source: "ipapi.co", Timezone: "America/Los_Angeles"},
		}},
		System: sys,
		Backup: bak,
	}
	_, err := PostureApply(context.Background(), "/tmp/posture.json", false, ports)
	if !errors.Is(err, ErrBackupExists) {
		t.Fatalf("PostureApply without force: err = %v, want ErrBackupExists", err)
	}
	if len(sys.applied) != 0 || bak.saved["/tmp/posture.json"].Timezone != "Europe/Berlin" {
		t.Fatalf("refused apply must not mutate system or overwrite backup")
	}

	if _, err := PostureApply(context.Background(), "/tmp/posture.json", true, ports); err != nil {
		t.Fatalf("PostureApply with force: %v", err)
	}
	if bak.saved["/tmp/posture.json"].Timezone != "Asia/Shanghai" || len(sys.applied) == 0 {
		t.Fatalf("forced apply must overwrite backup and apply steps, got backup=%+v applied=%d",
			bak.saved["/tmp/posture.json"], len(sys.applied))
	}
}

func TestPostureApplyRequiresOriginalTimezone(t *testing.T) {
	for _, zone := range []string{"", " \t"} {
		sys := &fakeSystem{state: port.SystemState{Timezone: zone, AutoTimezone: true}}
		bak := &fakeBackup{}
		ports := PosturePorts{
			GeoIP:  fakeGeoIP{obs: []port.EgressObservation{{Timezone: "UTC"}, {Timezone: "UTC"}}},
			System: sys,
			Backup: bak,
		}
		_, err := PostureApply(t.Context(), filepath.Join(t.TempDir(), "backup.json"), true, ports)
		if err == nil || len(bak.saved) != 0 || len(sys.applied) != 0 {
			t.Errorf("timezone %q: err=%v saved=%v applied=%v", zone, err, bak.saved, sys.applied)
		}
	}
}

func TestPostureApplyRefusesCollisionAtSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	sys := &fakeSystem{state: port.SystemState{Timezone: "Asia/Shanghai"}}
	ports := PosturePorts{
		GeoIP:  fakeGeoIP{obs: []port.EgressObservation{{Timezone: "UTC"}, {Timezone: "UTC"}}},
		System: sys,
		Backup: fs.New(),
	}
	_, err := PostureApply(t.Context(), path, false, ports)
	data, readErr := os.ReadFile(path)
	if !errors.Is(err, ErrBackupExists) || !errors.Is(err, os.ErrExist) || len(sys.applied) != 0 ||
		readErr != nil || string(data) != "original" {
		t.Fatalf("err=%v applied=%v backup=%q readErr=%v", err, sys.applied, data, readErr)
	}
}

func TestPostureApplyRejectsDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	sys := &fakeSystem{state: port.SystemState{Timezone: "Asia/Shanghai"}}
	ports := PosturePorts{
		GeoIP:  fakeGeoIP{obs: []port.EgressObservation{{Timezone: "UTC"}, {Timezone: "UTC"}}},
		System: sys,
		Backup: fs.New(),
	}
	if _, err := PostureApply(t.Context(), path, false, ports); !errors.Is(err, ErrBackupExists) {
		t.Errorf("existing directory: got %v, want ErrBackupExists", err)
	}
	if _, err := PostureApply(t.Context(), path, true, ports); err == nil || len(sys.applied) != 0 {
		t.Fatalf("forced write to directory: err=%v applied=%v", err, sys.applied)
	}
}

func TestPostureRestoreRejectsInvalidBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.json")
	for _, data := range []string{
		"", "{", "null", "{}",
		`{"auto_timezone":false,"location_services":false,"location_known":false}`,
		`{"timezone":null,"auto_timezone":false,"location_services":false,"location_known":false}`,
		`{"timezone":"","auto_timezone":false,"location_services":false,"location_known":false}`,
		`{"timezone":" \t","auto_timezone":false,"location_services":false,"location_known":false}`,
		`{"timezone":"UTC","location_services":false,"location_known":false}`,
		`{"timezone":"UTC","auto_timezone":false,"location_known":false}`,
		`{"timezone":"UTC","auto_timezone":false,"location_services":false}`,
		`{"timezone":"UTC","auto_timezone":null,"location_services":false,"location_known":false}`,
		`{"timezone":"UTC","auto_timezone":false,"location_services":null,"location_known":false}`,
		`{"timezone":"UTC","auto_timezone":false,"location_services":false,"location_known":null}`,
		`{"timezone":"UTC","auto_timezone":"false","location_services":false,"location_known":false}`,
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		sys := &fakeSystem{}
		_, err := PostureRestore(t.Context(), path, PosturePorts{System: sys, Backup: fs.New()})
		if err == nil || sys.restored != nil {
			t.Errorf("backup %q: err=%v restored=%+v", data, err, sys.restored)
		}
	}
}
