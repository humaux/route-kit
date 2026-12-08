package posture

import (
	"errors"
	"reflect"
	"testing"
)

func TestNewPlan(t *testing.T) {
	tests := []struct {
		name    string
		obs     Observation
		want    []Step
		wantErr error
	}{
		{
			name: "aligned device yields empty plan",
			obs:  Observation{EgressZones: []string{"Asia/Tokyo", "Asia/Tokyo"}, SystemZone: "Asia/Tokyo"},
			want: nil,
		},
		{
			name: "auto timezone is disabled before the zone changes",
			obs: Observation{
				EgressZones:      []string{"Asia/Tokyo", "Asia/Tokyo"},
				SystemZone:       "America/Los_Angeles",
				AutoTimezone:     true,
				LocationServices: true,
			},
			want: []Step{
				{Kind: StepDisableAutoTimezone, From: "on", To: "off"},
				{Kind: StepSetTimezone, From: "America/Los_Angeles", To: "Asia/Tokyo"},
				{Kind: StepDisableLocation, From: "on", To: "off"},
			},
		},
		{
			name: "auto timezone still disabled when zone already matches",
			obs:  Observation{EgressZones: []string{"Asia/Tokyo", "Asia/Tokyo"}, SystemZone: "Asia/Tokyo", AutoTimezone: true},
			want: []Step{{Kind: StepDisableAutoTimezone, From: "on", To: "off"}},
		},
		{
			name:    "disagreeing sources refuse to plan",
			obs:     Observation{EgressZones: []string{"Asia/Tokyo", "Asia/Taipei"}, SystemZone: "Asia/Tokyo"},
			wantErr: ErrEgressConflict,
		},
		{
			name:    "single source is not enough",
			obs:     Observation{EgressZones: []string{"Asia/Tokyo"}},
			wantErr: ErrInsufficientEgress,
		},
		{
			name:    "empty source counts as missing",
			obs:     Observation{EgressZones: []string{"Asia/Tokyo", ""}},
			wantErr: ErrInsufficientEgress,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewPlan(tt.obs)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if !reflect.DeepEqual(got.Steps, tt.want) {
				t.Fatalf("steps = %+v, want %+v", got.Steps, tt.want)
			}
			again, _ := NewPlan(tt.obs)
			if !reflect.DeepEqual(again, got) {
				t.Fatalf("plan is not deterministic")
			}
		})
	}
}

func TestStepKindNames(t *testing.T) {
	for k, want := range map[StepKind]string{
		StepDisableAutoTimezone: "disable-auto-timezone",
		StepSetTimezone:         "set-timezone",
		StepDisableLocation:     "disable-location",
	} {
		if k.String() != want {
			t.Fatalf("%d = %q, want %q", int(k), k.String(), want)
		}
	}
}
