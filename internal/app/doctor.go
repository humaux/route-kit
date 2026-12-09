package app

import (
	"context"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

type DoctorConfig struct {
	Raw        bool
	SystemZone string
}

type DoctorPorts struct {
	GeoIP  port.GeoIPClient
	Mihomo port.MihomoClient
}

type DoctorReport struct {
	Egress           []port.EgressObservation `json:"egress"`
	SystemTimezone   string                   `json:"system_timezone"`
	EgressTimezone   string                   `json:"egress_timezone,omitempty"`
	TimezoneAligned  bool                     `json:"timezone_aligned"`
	TimezoneConflict string                   `json:"timezone_conflict,omitempty"`
	Mihomo           port.MihomoStatus        `json:"mihomo"`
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
	return report, nil
}
