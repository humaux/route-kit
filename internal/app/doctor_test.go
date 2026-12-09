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

type fakeNetProbe struct {
	dns port.DNSCheck
	v6  port.IPv6Check
}

func (f fakeNetProbe) CheckDNS(_ context.Context, _ string) port.DNSCheck { return f.dns }
func (f fakeNetProbe) CheckIPv6(_ context.Context) port.IPv6Check         { return f.v6 }

func TestDoctorNetProbeRedaction(t *testing.T) {
	ports := DoctorPorts{
		NetProbe: fakeNetProbe{
			dns: port.DNSCheck{Host: "example.com", Addresses: []string{"198.51.100.5"}, FakeIP: false},
			v6:  port.IPv6Check{Reachable: true, IP: "2001:db8:abcd:1234::1", Prefix: "2001:db8:abcd::/48"},
		},
	}
	rep, err := Doctor(context.Background(), DoctorConfig{Raw: false, DNSHost: "example.com"}, ports)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if rep.DNS == nil || len(rep.DNS.Addresses) != 0 {
		t.Fatalf("expected non-fake-ip DNS addresses redacted, got %+v", rep.DNS)
	}
	if rep.IPv6 == nil || rep.IPv6.IP != "" || rep.IPv6.Prefix != "2001:db8:abcd::/48" {
		t.Fatalf("expected redacted IPv6 prefix only, got %+v", rep.IPv6)
	}

	rawRep, err := Doctor(context.Background(), DoctorConfig{Raw: true, DNSHost: "example.com"}, ports)
	if err != nil {
		t.Fatalf("Doctor raw: %v", err)
	}
	if len(rawRep.DNS.Addresses) != 1 || rawRep.IPv6.IP != "2001:db8:abcd:1234::1" {
		t.Fatalf("expected raw values preserved, got dns=%+v v6=%+v", rawRep.DNS, rawRep.IPv6)
	}
}

type fakeStun struct {
	candidates []port.StunCandidate
}

func (f fakeStun) Probe(_ context.Context, _ []string) []port.StunCandidate {
	return f.candidates
}

type fakeLocation struct {
	status port.LocationStatus
}

func (f fakeLocation) ReadLocation(_ context.Context) port.LocationStatus {
	return f.status
}

func TestDoctorWebRTCAndLocation(t *testing.T) {
	cases := []struct {
		name       string
		raw        bool
		egressIP   string
		candidates []port.StunCandidate
		wantStatus string
		wantIPKept bool
	}{
		{
			name:     "leak when public mapped IP differs from proxy egress",
			raw:      false,
			egressIP: "198.51.100.42",
			candidates: []port.StunCandidate{
				{Endpoint: "stun.l.google.com:19302", IP: "203.0.113.9", Prefix: "203.0.113.0/24"},
			},
			wantStatus: "possible_leak",
			wantIPKept: false,
		},
		{
			name:     "blocked or unknown when stun times out",
			raw:      false,
			egressIP: "198.51.100.42",
			candidates: []port.StunCandidate{
				{Endpoint: "stun.l.google.com:19302", Error: "i/o timeout"},
			},
			wantStatus: "blocked_or_unknown",
			wantIPKept: false,
		},
		{
			name:     "aligned when mapped IP matches proxy egress and raw preserved",
			raw:      true,
			egressIP: "198.51.100.42",
			candidates: []port.StunCandidate{
				{Endpoint: "stun.cloudflare.com:3478", IP: "198.51.100.42", Prefix: "198.51.100.0/24"},
			},
			wantStatus: "aligned",
			wantIPKept: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ports := DoctorPorts{
				GeoIP: fakeGeoIP{obs: []port.EgressObservation{
					{Source: "ipwho.is", IP: tc.egressIP, Prefix: "198.51.100.0/24", Timezone: "America/Los_Angeles"},
					{Source: "ipapi.co", IP: tc.egressIP, Prefix: "198.51.100.0/24", Timezone: "America/Los_Angeles"},
				}},
				Stun:     fakeStun{candidates: tc.candidates},
				Location: fakeLocation{status: port.LocationStatus{Known: false, Note: "manual check"}},
			}
			rep, err := Doctor(context.Background(), DoctorConfig{Raw: tc.raw, SystemZone: "America/Los_Angeles"}, ports)
			if err != nil {
				t.Fatalf("Doctor: %v", err)
			}
			if rep.WebRTC == nil || rep.WebRTC.Status != tc.wantStatus {
				t.Fatalf("webrtc = %+v, want status %q", rep.WebRTC, tc.wantStatus)
			}
			if len(rep.WebRTC.Candidates) > 0 {
				hasIP := rep.WebRTC.Candidates[0].IP != ""
				if hasIP != tc.wantIPKept {
					t.Fatalf("candidate IP kept = %v, want %v", hasIP, tc.wantIPKept)
				}
			}
			if rep.Location == nil || rep.Location.Note != "manual check" {
				t.Fatalf("unexpected location: %+v", rep.Location)
			}
		})
	}
}
