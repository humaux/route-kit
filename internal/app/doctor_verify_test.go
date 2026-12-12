package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type fakeRejectExtra struct{ rules []routing.Rule }

func (f fakeRejectExtra) ReadRejectExtra(_ string) ([]routing.Rule, error) { return f.rules, nil }

func doctorVerifyPorts(extra []routing.Rule) VerifyPorts {
	return VerifyPorts{
		Lock: &fakeLockReader{lock: port.Lock{SchemaVersion: 1, Sources: []port.LockEntry{
			{ID: "reject", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
		}}},
		AI:          &fakeAIReader{},
		WebRTC:      &fakeWebRTCReader{},
		RejectExtra: fakeRejectExtra{rules: extra},
		Source:      &fakeSource{data: map[string][]byte{"reject": []byte("ads.example.com\n")}},
		Samples: &fakeSamplesReader{samples: []routing.Sample{
			{Host: "cdn.tanx.com", Action: routing.ActionReject, Set: "reject"},
			{Host: "alog.umeng.com", Action: routing.ActionReject, Set: "reject"},
		}},
	}
}

func TestDoctorReportsFirstMatchInputErrors(t *testing.T) {
	const privateInput = "private-input.example"
	for _, tc := range []struct {
		name       string
		samples    string
		wantDetail string
	}{
		{"incomplete request", "", "--samples"},
		{"upstream error", "samples.json", "fetch pinned upstream"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ports := doctorVerifyPorts(nil)
			ports.Lock = &fakeLockReader{lock: port.Lock{Sources: []port.LockEntry{{ID: privateInput}}}}
			cfg := DoctorConfig{SystemZone: "UTC", Verify: &VerifyConfig{
				LockPath: "lock", AIPath: "ai.json", WebRTCPath: "webrtc.json", SamplesPath: tc.samples,
			}}
			rep, err := Doctor(context.Background(), cfg, DoctorPorts{Verify: ports})
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(rep)
			if err != nil {
				t.Fatal(err)
			}
			var output struct {
				Error string `json:"first_match_error"`
			}
			if err := json.Unmarshal(data, &output); err != nil {
				t.Fatal(err)
			}
			if output.Error == "" || !strings.Contains(output.Error, tc.wantDetail) {
				t.Fatalf("missing first-match input error in %s", data)
			}
			if rep.SystemTimezone != "UTC" || rep.FirstMatchChecked || rep.FirstMatchPass || strings.Contains(string(data), privateInput) {
				t.Fatalf("unexpected doctor report: %s", data)
			}
		})
	}
}

type fakeAIIP struct{}

func (fakeAIIP) ReadAIIP(_ string) ([]routing.Rule, error) {
	return routing.ParseCIDR("ai-ip", routing.ActionProxy, []byte("192.0.2.0/24"))
}

func TestDoctorDistinguishesRuleFailures(t *testing.T) {
	cfg := VerifyConfig{LockPath: "lock", AIPath: "ai", AIIPPath: "ai-ip", WebRTCPath: "webrtc", SamplesPath: "samples"}
	for _, tc := range []struct{ input, hint string }{
		{"private-input.example", "could not parse upstream cn-ip"},
		{"192.0.2.0/25", "--ai-ip overlaps upstream cn-ip"},
	} {
		ports := doctorVerifyPorts(nil)
		ports.Lock = &fakeLockReader{lock: port.Lock{Sources: []port.LockEntry{{ID: "cn-ip"}}}}
		ports.Source = &fakeSource{data: map[string][]byte{"cn-ip": []byte(tc.input)}}
		ports.AIIP = fakeAIIP{}
		rep, err := Doctor(context.Background(), DoctorConfig{Verify: &cfg}, DoctorPorts{Verify: ports})
		if err != nil || rep.FirstMatchChecked || rep.FirstMatchError != tc.hint {
			t.Errorf("doctor: got %q, %v, want %q", rep.FirstMatchError, err, tc.hint)
		}
		if _, err := Verify(cfg, ports); err == nil || !strings.Contains(err.Error(), tc.input) {
			t.Errorf("verify lost the original diagnostic: %v", err)
		}
	}
}

func TestVerifyRejectsEmptySamples(t *testing.T) {
	ports := doctorVerifyPorts(nil)
	ports.Samples = &fakeSamplesReader{}
	if _, err := Verify(VerifyConfig{}, ports); err == nil || !strings.Contains(err.Error(), "at least one sample") {
		t.Fatalf("empty samples should fail verification, got %v", err)
	}
}

func TestDoctorFirstMatchUsesRejectExtra(t *testing.T) {
	extra := []routing.Rule{
		{Set: "reject", Kind: routing.MatchSuffix, Value: "tanx.com", Action: routing.ActionReject},
		{Set: "reject", Kind: routing.MatchExact, Value: "alog.umeng.com", Action: routing.ActionReject},
	}
	run := func(t *testing.T, rejectExtraPath string) DoctorReport {
		t.Helper()
		cfg := DoctorConfig{Verify: &VerifyConfig{
			LockPath:        "upstream.lock",
			AIPath:          "ai.json",
			WebRTCPath:      "webrtc-guard.json",
			RejectExtraPath: rejectExtraPath,
			SamplesPath:     "first-match.json",
		}}
		rep, err := Doctor(context.Background(), cfg, DoctorPorts{Verify: doctorVerifyPorts(extra)})
		if err != nil {
			t.Fatalf("Doctor: %v", err)
		}
		return rep
	}

	withExtra := run(t, "data/sets/reject-extra.json")
	if !withExtra.FirstMatchChecked || !withExtra.FirstMatchPass || withExtra.FirstMatchFails != 0 {
		t.Fatalf("with reject-extra: checked=%v pass=%v fails=%d, want checked and passing",
			withExtra.FirstMatchChecked, withExtra.FirstMatchPass, withExtra.FirstMatchFails)
	}

	withoutExtra := run(t, "")
	if withoutExtra.FirstMatchPass || withoutExtra.FirstMatchFails != 2 {
		t.Fatalf("without reject-extra: pass=%v fails=%d, want 2 failing samples",
			withoutExtra.FirstMatchPass, withoutExtra.FirstMatchFails)
	}
}
