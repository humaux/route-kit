package app

import (
	"context"
	"net/netip"
	"strings"

	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/port"
)

type DoctorConfig struct {
	Raw             bool
	ProxyConfigured bool
	SystemZone      string
	DNSHost         string
	StunEndpoints   []string
	Verify          *VerifyConfig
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
	Status             string               `json:"status"`
	Scope              string               `json:"scope"`
	ProxyGuidance      string               `json:"proxy_guidance,omitempty"`
	SpecialUse         int                  `json:"special_use"`
	SameFamilyMatch    int                  `json:"same_family_match"`
	SameFamilyMismatch int                  `json:"same_family_mismatch"`
	NoSameFamilyEgress int                  `json:"no_same_family_egress"`
	ProbeFailed        int                  `json:"probe_failed"`
	Candidates         []port.StunCandidate `json:"candidates"`
}

type DoctorReport struct {
	Egress            []port.EgressObservation `json:"egress"`
	SystemTimezone    string                   `json:"system_timezone"`
	EgressTimezone    string                   `json:"egress_timezone,omitempty"`
	TimezoneAligned   bool                     `json:"timezone_aligned"`
	TimezoneConflict  string                   `json:"timezone_conflict,omitempty"`
	Mihomo            port.MihomoStatus        `json:"mihomo"`
	DNS               *port.DNSCheck           `json:"dns,omitempty"`
	DNSSkipped        bool                     `json:"dns_skipped,omitempty"`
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
	egressIPs := make(map[netip.Addr]struct{})
	if ports.GeoIP != nil {
		obs, err := ports.GeoIP.Lookup(ctx)
		if err != nil {
			report.TimezoneConflict = err.Error()
		} else {
			zones := make([]string, 0, len(obs))
			redacted := make([]port.EgressObservation, 0, len(obs))
			for _, o := range obs {
				zones = append(zones, o.Timezone)
				if addr, usable := webRTCAddr(o.IP); usable {
					egressIPs[addr] = struct{}{}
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
		dnsHost := strings.TrimSpace(cfg.DNSHost)
		if dnsHost == "" && !cfg.ProxyConfigured {
			dnsHost = "api.anthropic.com"
		}
		if dnsHost == "" {
			report.DNSSkipped = true
		} else {
			dnsRes := ports.NetProbe.CheckDNS(ctx, dnsHost)
			if !cfg.Raw {
				var fake []string
				if dnsRes.FakeIP {
					for _, s := range dnsRes.Addresses {
						if addr, err := netip.ParseAddr(s); err == nil && fakeIPRange.Contains(addr) {
							fake = append(fake, s)
						}
					}
				}
				dnsRes.Addresses = fake
				if dnsRes.Error != "" {
					dnsRes.Error = "dns lookup failed"
				}
			}
			report.DNS = &dnsRes
		}

		v6Res := ports.NetProbe.CheckIPv6(ctx)
		if !cfg.Raw {
			v6Res.IP = ""
			if v6Res.Error != "" {
				v6Res.Error = "ipv6 probe failed"
			}
		}
		report.IPv6 = &v6Res
	}
	if ports.Stun != nil {
		// The adapter falls back to public endpoints for any empty list.
		if len(cfg.StunEndpoints) == 0 && (cfg.ProxyConfigured || cfg.StunEndpoints != nil) {
			report.WebRTC = &WebRTCReport{Status: "skipped", Scope: "stun_only", Candidates: []port.StunCandidate{}}
		} else {
			rawCandidates := ports.Stun.Probe(ctx, cfg.StunEndpoints)
			report.WebRTC = evaluateWebRTC(rawCandidates, egressIPs, cfg.Raw)
		}
		if cfg.ProxyConfigured {
			report.WebRTC.ProxyGuidance = "The IPv6 check uses the proxy and cannot establish native IPv6 connectivity. " +
				"--stun and --dns-host explicitly enable UDP and system DNS checks outside --proxy. " +
				"Browser WebRTC UDP can bypass an HTTP/SOCKS proxy. " +
				"mDNS can hide local addresses while STUN still reveals a mapped address. " +
				"Neither stun_only nor blocked_or_unknown proves browser safety. " +
				"Restrict non-proxied UDP in the browser or verify tunnel coverage for WebRTC UDP. " +
				"For a separate desktop Chrome profile, ensure your system proxy or VPN covers Chrome. " +
				"From the repository root, run scripts/chrome-webrtc.cmd on Windows or sh scripts/chrome-webrtc.sh on macOS/Linux. " +
				"If you downloaded only the CLI, get the launcher and instructions at https://github.com/humaux/route-kit#chrome-webrtc " +
				"and review the script before running it. " +
				"Existing windows stay unchanged. Test voice and video calls afterward."
		}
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

var fakeIPRange = netip.MustParsePrefix("198.18.0.0/15")

// IsGlobalUnicast includes special-use ranges. Documentation prefixes remain usable as test stand-ins.
var webRTCExcluded = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	fakeIPRange,
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/63"),
	netip.MustParsePrefix("2001:2::/48"),
	netip.MustParsePrefix("5f00::/16"),
	netip.MustParsePrefix("fec0::/10"),
}

// Keep special-use addresses distinguishable from malformed probe results.
func webRTCAddr(s string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(s)
	if err != nil || addr.Zone() != "" {
		return netip.Addr{}, false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return addr, false
	}
	for _, p := range webRTCExcluded {
		if p.Contains(addr) {
			return addr, false
		}
	}
	return addr, true
}

func evaluateWebRTC(raw []port.StunCandidate, egressIPs map[netip.Addr]struct{}, keepRaw bool) *WebRTCReport {
	report := &WebRTCReport{
		Scope:      "stun_only",
		Status:     "blocked_or_unknown",
		Candidates: make([]port.StunCandidate, 0, len(raw)),
	}
	comparable := make(map[int]bool)
	for ip := range egressIPs {
		comparable[ip.BitLen()] = true
	}
	for _, c := range raw {
		addr, usable := webRTCAddr(c.IP)
		_, match := egressIPs[addr]
		switch {
		case c.Error != "" || !addr.IsValid():
			report.ProbeFailed++
		case !usable:
			report.SpecialUse++
		case !comparable[addr.BitLen()]:
			report.NoSameFamilyEgress++
		case match:
			report.SameFamilyMatch++
		default:
			report.SameFamilyMismatch++
		}
		if !keepRaw {
			c.IP = ""
			if c.Error != "" {
				c.Error = "stun probe failed"
			}
		}
		report.Candidates = append(report.Candidates, c)
	}
	if report.SameFamilyMismatch > 0 {
		report.Status = "possible_leak"
	} else if report.SameFamilyMatch > 0 {
		report.Status = "aligned"
	}
	return report
}
