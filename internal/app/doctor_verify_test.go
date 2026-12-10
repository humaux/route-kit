package app

import (
	"context"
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
