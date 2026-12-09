package app

import (
	"context"
	"errors"
	"testing"

	"github.com/humaux/route-kit/internal/port"
)

type fakeGeoIP struct {
	obs []port.EgressObservation
	err error
}

func (f fakeGeoIP) Lookup(_ context.Context) ([]port.EgressObservation, error) {
	return f.obs, f.err
}

type fakeMihomo struct {
	status port.MihomoStatus
	err    error
}

func (f fakeMihomo) Inspect(_ context.Context) (port.MihomoStatus, error) {
	return f.status, f.err
}

func TestDoctorRedactsByDefaultAndDetectsAlignment(t *testing.T) {
	ports := DoctorPorts{
		GeoIP: fakeGeoIP{obs: []port.EgressObservation{
			{Source: "ipwho.is", IP: "198.51.100.42", Prefix: "198.51.100.0/24", ASN: "AS64512", Country: "US", Timezone: "America/Los_Angeles"},
			{Source: "ipapi.co", IP: "198.51.100.42", Prefix: "198.51.100.0/24", ASN: "AS64512", Country: "US", Timezone: "America/Los_Angeles"},
		}},
		Mihomo: fakeMihomo{status: port.MihomoStatus{Reachable: true, Version: "v1.19.34", Mode: "rule", ProxyCount: 5, RuleCount: 7}},
	}
	rep, err := Doctor(context.Background(), DoctorConfig{Raw: false, SystemZone: "America/Los_Angeles"}, ports)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !rep.TimezoneAligned || rep.EgressTimezone != "America/Los_Angeles" || rep.TimezoneConflict != "" {
		t.Fatalf("unexpected timezone state: %+v", rep)
	}
	for _, o := range rep.Egress {
		if o.IP != "" {
			t.Fatalf("expected redacted IP, got %q", o.IP)
		}
	}
	if !rep.Mihomo.Reachable || rep.Mihomo.ProxyCount != 5 {
		t.Fatalf("unexpected mihomo state: %+v", rep.Mihomo)
	}

	rawRep, err := Doctor(context.Background(), DoctorConfig{Raw: true, SystemZone: "Asia/Tokyo"}, ports)
	if err != nil {
		t.Fatalf("Doctor raw: %v", err)
	}
	if rawRep.TimezoneAligned {
		t.Fatalf("expected misaligned timezone")
	}
	if rawRep.Egress[0].IP != "198.51.100.42" {
		t.Fatalf("expected raw IP preserved, got %q", rawRep.Egress[0].IP)
	}
}

func TestDoctorConflictAndUnreachableMihomo(t *testing.T) {
	ports := DoctorPorts{
		GeoIP: fakeGeoIP{obs: []port.EgressObservation{
			{Source: "ipwho.is", Prefix: "198.51.100.0/24", Timezone: "America/Los_Angeles"},
			{Source: "ipapi.co", Prefix: "203.0.113.0/24", Timezone: "Asia/Tokyo"},
		}},
		Mihomo: fakeMihomo{err: errors.New("connection refused")},
	}
	rep, err := Doctor(context.Background(), DoctorConfig{SystemZone: "America/Los_Angeles"}, ports)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if rep.TimezoneAligned || rep.TimezoneConflict == "" {
		t.Fatalf("expected timezone conflict, got %+v", rep)
	}
	if rep.Mihomo.Reachable {
		t.Fatalf("expected unreachable mihomo")
	}
}
