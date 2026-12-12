package app

import (
	"context"
	"net/netip"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

type DoctorConfig struct {
	Raw           bool
	SystemZone    string
	DNSHost       string
	StunEndpoints []string
	Verify        *VerifyConfig
}

type DoctorPorts struct {
	GeoIP    port.GeoIPClient
	Mihomo   port.MihomoClient
	NetProbe port.NetProbe
	Stun     port.StunProbe
	Location port.LocationReader
	Verify   VerifyPorts
}

type WebRTCReport struct {
	Status     string               `json:"status"`
	Candidates []port.StunCandidate `json:"candidates"`
}

type DoctorReport struct {
	Egress            []port.EgressObservation `json:"egress"`
	SystemTimezone    string                   `json:"system_timezone"`
	EgressTimezone    string                   `json:"egress_timezone,omitempty"`
	TimezoneAligned   bool                     `json:"timezone_aligned"`
	TimezoneConflict  string                   `json:"timezone_conflict,omitempty"`
	Mihomo            port.MihomoStatus        `json:"mihomo"`
	DNS               *port.DNSCheck           `json:"dns,omitempty"`
	IPv6              *port.IPv6Check          `json:"ipv6,omitempty"`
	WebRTC            *WebRTCReport            `json:"webrtc,omitempty"`
	Location          *port.LocationStatus     `json:"location,omitempty"`
	FirstMatchChecked bool                     `json:"first_match_checked,omitempty"`
	FirstMatchPass    bool                     `json:"first_match_pass,omitempty"`
	FirstMatchFails   int                      `json:"first_match_fails,omitempty"`
	FirstMatchError   string                   `json:"first_match_error,omitempty"`
}

func Doctor(ctx context.Context, cfg DoctorConfig, ports DoctorPorts) (DoctorReport, error) {
	report := DoctorReport{
		SystemTimezone: cfg.SystemZone,
	}
	egressIPs := make(map[string]struct{})
	if ports.GeoIP != nil {
		obs, err := ports.GeoIP.Lookup(ctx)
		if err != nil {
			report.TimezoneConflict = err.Error()
		} else {
			zones := make([]string, 0, len(obs))
			redacted := make([]port.EgressObservation, 0, len(obs))
			for _, o := range obs {
				zones = append(zones, o.Timezone)
				if o.IP != "" {
					egressIPs[o.IP] = struct{}{}
				}
				if !cfg.Raw {
					o.IP = ""
				}
				redacted = append(redacted, o)
			}
			report.Egress = redacted
			plan, err := posture.NewPlan(posture.Observation{
				EgressZones: zones,
				SystemZone:  cfg.SystemZone,
			})
			if err != nil {
				report.TimezoneConflict = err.Error()
			} else {
				report.EgressTimezone = plan.Target
				report.TimezoneAligned = cfg.SystemZone == plan.Target
			}
		}
	}
	if ports.Mihomo != nil {
		status, err := ports.Mihomo.Inspect(ctx)
		if err == nil {
			report.Mihomo = status
		}
	}
	if ports.NetProbe != nil {
		dnsHost := cfg.DNSHost
		if dnsHost == "" {
			dnsHost = "api.anthropic.com"
		}
		dnsRes := ports.NetProbe.CheckDNS(ctx, dnsHost)
		if !cfg.Raw && !dnsRes.FakeIP {
			dnsRes.Addresses = nil
		}
		report.DNS = &dnsRes

		v6Res := ports.NetProbe.CheckIPv6(ctx)
		if !cfg.Raw {
			v6Res.IP = ""
		}
		report.IPv6 = &v6Res
	}
	if ports.Stun != nil {
		rawCandidates := ports.Stun.Probe(ctx, cfg.StunEndpoints)
		report.WebRTC = evaluateWebRTC(rawCandidates, egressIPs, cfg.Raw)
	}
	if ports.Location != nil {
		loc := ports.Location.ReadLocation(ctx)
		report.Location = &loc
	}
	if v := cfg.Verify; v != nil {
		if v.LockPath == "" || v.AIPath == "" || v.WebRTCPath == "" || v.SamplesPath == "" {
			report.FirstMatchError = "first-match verification requires --lock, --ai, --webrtc and --samples"
		} else if mismatches, err := Verify(*v, ports.Verify); err != nil {
			report.FirstMatchError = "could not verify samples"
			if failure, ok := err.(*ruleInputError); ok {
				report.FirstMatchError = failure.hint
			}
		} else {
			report.FirstMatchChecked = true
			report.FirstMatchFails = len(mismatches)
			report.FirstMatchPass = len(mismatches) == 0
		}
	}
	return report, nil
}

func evaluateWebRTC(raw []port.StunCandidate, egressIPs map[string]struct{}, keepRaw bool) *WebRTCReport {
	out := make([]port.StunCandidate, 0, len(raw))
	mappedCount := 0
	possibleLeak := false
	for _, c := range raw {
		if c.IP != "" {
			if addr, err := netip.ParseAddr(c.IP); err == nil {
				mappedCount++
				isPublic := addr.IsGlobalUnicast() && !addr.IsPrivate() && !addr.IsLoopback() && !addr.IsLinkLocalUnicast()
				if isPublic && len(egressIPs) > 0 {
					if _, ok := egressIPs[c.IP]; !ok {
						possibleLeak = true
					}
				}
			}
		}
		if !keepRaw {
			c.IP = ""
		}
		out = append(out, c)
	}
	status := "blocked_or_unknown"
	if possibleLeak {
		status = "possible_leak"
	} else if mappedCount > 0 && len(egressIPs) > 0 {
		status = "aligned"
	}
	return &WebRTCReport{
		Status:     status,
		Candidates: out,
	}
}
