package app

import (
	"context"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

type DoctorConfig struct {
	Raw        bool
	SystemZone string
	DNSHost    string
	Verify     *VerifyConfig
}

type DoctorPorts struct {
	GeoIP    port.GeoIPClient
	Mihomo   port.MihomoClient
	NetProbe port.NetProbe
	Verify   VerifyPorts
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
	FirstMatchChecked bool                     `json:"first_match_checked,omitempty"`
	FirstMatchPass    bool                     `json:"first_match_pass,omitempty"`
	FirstMatchFails   int                      `json:"first_match_fails,omitempty"`
}

func Doctor(ctx context.Context, cfg DoctorConfig, ports DoctorPorts) (DoctorReport, error) {
	report := DoctorReport{
		SystemTimezone: cfg.SystemZone,
	}
	if ports.GeoIP != nil {
		obs, err := ports.GeoIP.Lookup(ctx)
		if err != nil {
			report.TimezoneConflict = err.Error()
		} else {
			zones := make([]string, 0, len(obs))
			redacted := make([]port.EgressObservation, 0, len(obs))
			for _, o := range obs {
				zones = append(zones, o.Timezone)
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
			dnsHost = "statsig.anthropic.com"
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
	if cfg.Verify != nil {
		mismatches, err := Verify(*cfg.Verify, ports.Verify)
		if err == nil {
			report.FirstMatchChecked = true
			report.FirstMatchFails = len(mismatches)
			report.FirstMatchPass = len(mismatches) == 0
		}
	}
	return report, nil
}
