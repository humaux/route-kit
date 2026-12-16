package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/adapter/fs"
	"github.com/humaux/route-kit/internal/app"
	"github.com/humaux/route-kit/internal/port"
)

func TestResolveLocalTimezoneUsesSystemAdapter(t *testing.T) {
	got := resolveLocalTimezone(context.Background(), func(context.Context) (port.SystemState, error) {
		return port.SystemState{Timezone: "Asia/Shanghai"}, nil
	})
	if got != "Asia/Shanghai" {
		t.Fatalf("got %q, want Asia/Shanghai", got)
	}
}

func TestResolveLocalTimezoneFallsBackOnError(t *testing.T) {
	got := resolveLocalTimezone(context.Background(), func(context.Context) (port.SystemState, error) {
		return port.SystemState{}, errors.New("boom")
	})
	if got == "" {
		t.Fatal("expected non-empty fallback timezone")
	}
}

func TestDoctorFirstMatchFlagsAndReports(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, data := range map[string]string{
		"lock.json":    `{"schema_version":1,"sources":[]}`,
		"empty.json":   `[]`,
		"null.json":    `null`,
		"ai-ip.json":   `[{"kind":"cidr","value":"192.0.2.0/24"}]`,
		"samples.json": `[{"ip":"192.0.2.7","action":"PROXY","set":"ai-ip"}]`,
	} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const rules = "--lock lock.json --ai empty.json --webrtc empty.json"
	const required = rules + " --samples samples.json"
	const missing = "private-input.example"
	for _, tc := range []struct {
		name, args, text string
		checked, pass    bool
		fails            int
		wantError        bool
		detail           string
	}{
		{name: "ordinary doctor"},
		{name: "ai-ip match", args: required + " --ai-ip ai-ip.json", text: "pass=true fails=0", checked: true, pass: true},
		{name: "same action but wrong set", args: required, text: "pass=false fails=1", checked: true, fails: 1},
		{name: "only optional input", args: "--ai-ip ai-ip.json", text: "error=", wantError: true},
		{name: "explicit empty input", args: "--lock=", text: "error=", wantError: true},
		{name: "rule input error", args: required + " --ai-ip " + missing, text: "error=", wantError: true, detail: "--ai-ip"},
		{name: "sample input error", args: rules + " --samples " + missing, text: "error=", wantError: true, detail: "--samples"},
		{name: "empty samples", args: rules + " --samples empty.json", text: "error=", wantError: true, detail: "at least one sample"},
		{name: "null samples", args: rules + " --samples null.json", text: "error=", wantError: true, detail: "at least one sample"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := app.DoctorConfig{SystemZone: "UTC"}
			flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
			doctorConfigFlags(flags, &cfg)
			if err := flags.Parse(strings.Fields(tc.args)); err != nil {
				t.Fatal(err)
			}
			rep, err := app.Doctor(context.Background(), cfg, app.DoctorPorts{Verify: verifyPorts(fs.New())})
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := writeDoctorReport(&output, rep, false, false); err != nil {
				t.Fatal(err)
			}
			body := output.String()
			if !strings.Contains(body, "system_timezone: UTC") || strings.Contains(body, missing) ||
				!strings.Contains(body, tc.detail) ||
				strings.Contains(body, "first_match: ") != (tc.text != "") ||
				(tc.text != "" && !strings.Contains(body, "first_match: "+tc.text)) {
				t.Fatalf("unexpected text report: %s", body)
			}
			output.Reset()
			if err := writeDoctorReport(&output, rep, false, true); err != nil {
				t.Fatal(err)
			}
			var got app.DoctorReport
			if err := json.Unmarshal(output.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.SystemTimezone != "UTC" || got.FirstMatchChecked != tc.checked || got.FirstMatchPass != tc.pass ||
				!strings.Contains(got.FirstMatchError, tc.detail) ||
				got.FirstMatchFails != tc.fails || (got.FirstMatchError != "") != tc.wantError || strings.Contains(output.String(), missing) {
				t.Fatalf("unexpected JSON report: %s", output.String())
			}
		})
	}
}

type doctorProbes []port.StunCandidate

func (doctorProbes) Lookup(context.Context) ([]port.EgressObservation, error) {
	return []port.EgressObservation{{IP: "198.51.100.42", Timezone: "UTC"}}, nil
}

func (p doctorProbes) Probe(context.Context, []string) []port.StunCandidate {
	return p
}

// Record the calls at the network boundary, including a nil STUN list which
// would make the real adapter contact its public defaults.
type doctorProbeLog struct {
	stun, dns, ipv6 int
	endpoints       []string
	host            string
}

func (p *doctorProbeLog) Probe(_ context.Context, endpoints []string) []port.StunCandidate {
	p.stun++
	p.endpoints = endpoints
	return nil
}

func (p *doctorProbeLog) CheckDNS(_ context.Context, host string) port.DNSCheck {
	p.dns++
	p.host = host
	return port.DNSCheck{Host: host}
}

func (p *doctorProbeLog) CheckIPv6(context.Context) port.IPv6Check {
	p.ipv6++
	return port.IPv6Check{}
}

func TestDoctorProxySkipsDirectProbes(t *testing.T) {
	for _, scheme := range []string{"http", "socks5"} {
		t.Run(scheme, func(t *testing.T) {
			cfg := app.DoctorConfig{Raw: scheme == "socks5"}
			flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
			doctorConfigFlags(flags, &cfg)
			if err := flags.Parse([]string{"--proxy", scheme + "://proxy.invalid:7890"}); err != nil {
				t.Fatal(err)
			}
			var log doctorProbeLog
			rep, err := app.Doctor(context.Background(), cfg, app.DoctorPorts{Stun: &log, NetProbe: &log})
			if err != nil {
				t.Fatal(err)
			}
			if log.stun != 0 || log.dns != 0 || log.ipv6 != 1 {
				t.Fatalf("proxy-only doctor invoked STUN=%d system DNS=%d IPv6=%d, want 0/0/1", log.stun, log.dns, log.ipv6)
			}
			if rep.WebRTC == nil || rep.WebRTC.Status != "skipped" || rep.DNS != nil || !rep.DNSSkipped {
				t.Fatal("an unsent probe must not count as a measurement")
			}
			var text, data bytes.Buffer
			if err := writeDoctorReport(&text, rep, cfg.Raw, false); err != nil {
				t.Fatal(err)
			}
			if err := writeDoctorReport(&data, rep, cfg.Raw, true); err != nil {
				t.Fatal(err)
			}
			var got app.DoctorReport
			if err := json.Unmarshal(data.Bytes(), &got); err != nil || !got.DNSSkipped || got.DNS != nil ||
				got.WebRTC == nil || got.WebRTC.Status != "skipped" || got.WebRTC.Candidates == nil ||
				!strings.Contains(text.String(), "dns: skipped\n") || !strings.Contains(text.String(), "webrtc: status=skipped\n") {
				t.Error("expected explicit skips in JSON and text")
			}
		})
	}
}

func TestDoctorDirectProbeFlags(t *testing.T) {
	const proxy = "--proxy=http://proxy.invalid:7890"
	for _, tc := range []struct {
		name      string
		args      []string
		host      string
		stun      int
		endpoints string
	}{
		{"defaults", nil, "api.anthropic.com", 1, ""},
		{"empty proxy", []string{"--proxy="}, "api.anthropic.com", 1, ""},
		{"DNS only", []string{"--dns-host=lookup.invalid", proxy}, "lookup.invalid", 0, ""},
		{"STUN only", []string{proxy, "--stun= a.invalid:3478, ,b.invalid:3479 "}, "", 1, "a.invalid:3478,b.invalid:3479"},
		{"both", []string{"--stun=a.invalid:3478", proxy, "--dns-host=lookup.invalid"}, "lookup.invalid", 1, "a.invalid:3478"},
		{"clear values", []string{proxy, "--stun=a.invalid:3478", "--stun=, ,", "--dns-host= "}, "", 0, ""},
		{"empty list", []string{"--stun="}, "api.anthropic.com", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cfg app.DoctorConfig
			flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
			doctorConfigFlags(flags, &cfg)
			if err := flags.Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			var log doctorProbeLog
			rep, err := app.Doctor(context.Background(), cfg, app.DoctorPorts{Stun: &log, NetProbe: &log})
			if err != nil {
				t.Fatal(err)
			}
			if log.ipv6 != 1 || log.host != tc.host || (log.dns == 0) != (tc.host == "") ||
				rep.DNSSkipped != (tc.host == "") || (rep.DNS == nil) != rep.DNSSkipped ||
				log.stun != tc.stun || strings.Join(log.endpoints, ",") != tc.endpoints {
				t.Fatalf("unexpected probes: %+v, dns_skipped=%t", log, rep.DNSSkipped)
			}
			want := "blocked_or_unknown"
			if tc.stun == 0 {
				want = "skipped"
			}
			if rep.WebRTC == nil || rep.WebRTC.Status != want {
				t.Errorf("expected STUN status %q", want)
			}
		})
	}
}

func TestDoctorWebRTCClientEvidence(t *testing.T) {
	enabled, disabled := true, false
	for _, tc := range []struct {
		client port.MihomoStatus
		want   string
	}{
		{port.MihomoStatus{}, "tun=unknown guard_listed=unknown"},
		{port.MihomoStatus{Reachable: true, Mode: "global", TUNEnabled: &disabled, WebRTCGuardListed: &enabled}, "tun=off guard_listed=yes"},
		{port.MihomoStatus{Reachable: true, Mode: "rule", TUNEnabled: &enabled, WebRTCGuardListed: &disabled}, "tun=on guard_listed=no"},
	} {
		var text bytes.Buffer
		if err := writeDoctorReport(&text, app.DoctorReport{Mihomo: tc.client}, false, false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text.String(), tc.want+" browser_udp=unverified") {
			t.Errorf("missing WebRTC client evidence for %s", tc.want)
		}
	}
}

func TestDoctorWebRTCProxyGuidance(t *testing.T) {
	const address = "sample-user:sample-pass@proxy.example.invalid:54321"
	for _, tc := range []struct {
		name string
		args []string
		raw  bool
		want bool
	}{
		{name: "no proxy"},
		{name: "empty proxy", args: []string{"--proxy="}},
		{name: "HTTP proxy", args: []string{"--proxy", "http://" + address}, want: true},
		{name: "SOCKS proxy in raw mode", args: []string{"--proxy", "socks5://" + address}, raw: true, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := app.DoctorConfig{Raw: tc.raw}
			flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
			proxyURL := doctorConfigFlags(flags, &cfg)
			if err := flags.Parse(tc.args); err != nil {
				t.Fatal("doctor flags rejected")
			}
			geo, probe, err := doctorClients(*proxyURL)
			if err != nil {
				t.Fatal("doctor clients rejected proxy configuration")
			}
			// Environment proxies skip localhost. Explicit proxy URLs must still apply.
			req := httptest.NewRequest(http.MethodGet, "https://localhost/", nil)
			for name, client := range map[string]*http.Client{"GeoIP": geo.HTTPClient, "NetProbe": probe.HTTPClient} {
				u, err := client.Transport.(*http.Transport).Proxy(req)
				if err != nil || (u != nil) != tc.want || (tc.want && u.String() != tc.args[1]) {
					t.Errorf("%s received the wrong proxy setting", name)
				}
			}
			rep, err := app.Doctor(context.Background(), cfg, app.DoctorPorts{Stun: doctorProbes{}})
			if err != nil {
				t.Fatal(err)
			}
			var text, data bytes.Buffer
			if err := writeDoctorReport(&text, rep, tc.raw, false); err != nil {
				t.Fatal(err)
			}
			if err := writeDoctorReport(&data, rep, tc.raw, true); err != nil {
				t.Fatal(err)
			}
			var got struct{ WebRTC map[string]any }
			if err := json.Unmarshal(data.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			hint, present := got.WebRTC["proxy_guidance"]
			textPresent := strings.Contains(text.String(), "HTTP/SOCKS")
			if present != tc.want || textPresent != tc.want {
				t.Fatalf("proxy guidance present in JSON/text = %v/%v, want %v", present, textPresent, tc.want)
			}
			if tc.want {
				s, ok := hint.(string)
				if !ok || !strings.Contains(text.String(), "  proxy_guidance: "+s+"\n") {
					t.Fatal("expected the same guidance in both outputs")
				}
				for _, phrase := range []string{"IPv6 check uses the proxy", "--stun", "--dns-host", "WebRTC UDP can bypass", "HTTP/SOCKS", "mDNS", "mapped address", "stun_only", "blocked_or_unknown", "browser safety", "non-proxied UDP", "tunnel coverage", "voice and video calls", "chrome-webrtc.cmd", "chrome-webrtc.sh", "system proxy or VPN", "repository root", "https://github.com/humaux/route-kit#chrome-webrtc"} {
					if !strings.Contains(s, phrase) {
						t.Errorf("proxy guidance missing %q", phrase)
					}
				}
			}
			for _, private := range []string{"sample-user", "sample-pass", "proxy.example.invalid", "54321"} {
				if strings.Contains(text.String(), private) || strings.Contains(data.String(), private) {
					t.Error("proxy input leaked into the report")
				}
			}
		})
	}
}

func TestDoctorSTUNEvidenceReports(t *testing.T) {
	const match = "198.51.100.42"
	const mismatch = "203.0.113.9"
	for _, tc := range []struct {
		probes        doctorProbes
		count, status string
	}{
		{doctorProbes{{IP: "198.18.0.1"}}, "special_use", "blocked_or_unknown"},
		{doctorProbes{{IP: "2001:db8::1"}}, "no_same_family_egress", "blocked_or_unknown"},
		{doctorProbes{{IP: mismatch, Error: "private details"}}, "probe_failed", "blocked_or_unknown"},
		{doctorProbes{{IP: "invalid"}}, "probe_failed", "blocked_or_unknown"},
		{doctorProbes{{IP: "::ffff:" + match}}, "same_family_match", "aligned"},
		{doctorProbes{{IP: mismatch}, {IP: match}}, "same_family_mismatch", "possible_leak"},
	} {
		t.Run(tc.count, func(t *testing.T) {
			rep, err := app.Doctor(context.Background(), app.DoctorConfig{SystemZone: "UTC"},
				app.DoctorPorts{GeoIP: tc.probes, Stun: tc.probes})
			if err != nil {
				t.Fatal(err)
			}
			var text, data bytes.Buffer
			if err := writeDoctorReport(&text, rep, false, false); err != nil {
				t.Fatal(err)
			}
			if err := writeDoctorReport(&data, rep, false, true); err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{match, mismatch, "198.18.0.1", "2001:db8::1", "private details"} {
				if strings.Contains(text.String(), secret) || strings.Contains(data.String(), secret) {
					t.Fatal("unredacted STUN output")
				}
			}
			for _, want := range []string{"webrtc: status=" + tc.status, "scope=stun_only", "browser ICE candidates not observable", tc.count + "=1"} {
				if !strings.Contains(text.String(), want) {
					t.Errorf("missing %q in text report: %s", want, text.String())
				}
			}
			var got struct{ WebRTC map[string]any }
			if err := json.Unmarshal(data.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.WebRTC["scope"] != "stun_only" || got.WebRTC["status"] != tc.status || got.WebRTC[tc.count] != float64(1) {
				t.Errorf("unexpected JSON report: %s", data.String())
			}
		})
	}
}
