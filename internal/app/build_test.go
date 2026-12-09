package app

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type fakeLockReader struct{ lock port.Lock }

func (f *fakeLockReader) ReadLock(_ string) (port.Lock, error) { return f.lock, nil }

type fakeAIReader struct{ rules []routing.Rule }

func (f *fakeAIReader) ReadAI(_ string) ([]routing.Rule, error) { return f.rules, nil }

type fakeWebRTCReader struct{ rules []routing.Rule }

func (f *fakeWebRTCReader) ReadWebRTC(_ string) ([]routing.Rule, error) { return f.rules, nil }

type fakeSource struct{ data map[string][]byte }

func (f *fakeSource) Fetch(entry port.LockEntry) ([]byte, error) {
	d, ok := f.data[entry.ID]
	if !ok {
		return nil, fmt.Errorf("fakeSource: unknown id %s", entry.ID)
	}
	return d, nil
}

type fakeSink struct{ written map[string][]byte }

func (f *fakeSink) Write(name string, data []byte) error {
	if f.written == nil {
		f.written = make(map[string][]byte)
	}
	f.written[name] = data
	return nil
}

type fakeEmitter struct{}

func (f *fakeEmitter) Emit(setID string, rules []routing.Rule) []port.EmitOutput {
	name := "mihomo/" + setID + ".list"
	var buf []byte
	for _, r := range rules {
		switch r.Kind {
		case routing.MatchSuffix:
			buf = append(buf, []byte("+."+r.Value+"\n")...)
		case routing.MatchExact:
			buf = append(buf, []byte(r.Value+"\n")...)
		case routing.MatchKeyword, routing.MatchCIDR, routing.MatchPort:
		}
	}
	return []port.EmitOutput{{Name: name, Data: buf}}
}

type fakeManifest struct{}

func (f *fakeManifest) WriteManifest(_ string, _ string, _ map[string][]byte) error { return nil }

type fakeSamplesReader struct{ samples []routing.Sample }

func (f *fakeSamplesReader) ReadSamples(_ string) ([]routing.Sample, error) {
	return f.samples, nil
}

func TestBuildWithFakePorts(t *testing.T) {
	lock := port.Lock{
		SchemaVersion: 1,
		Sources: []port.LockEntry{
			{ID: "proxy", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "direct", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "reject", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "private", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "cn-ip", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
		},
	}
	aiRules := []routing.Rule{
		{Set: "ai", Kind: routing.MatchSuffix, Value: "anthropic.com", Action: routing.ActionProxy},
	}
	p1, _ := netip.ParsePrefix("1.1.8.0/24")
	webrtcRules := []routing.Rule{
		{Set: "webrtc-guard", Kind: routing.MatchPort, Port: 3478, Action: routing.ActionReject},
	}
	cnipData := fmt.Sprintf("%s\n", p1.String())
	src := &fakeSource{data: map[string][]byte{
		"proxy":   []byte("github.com\n"),
		"direct":  []byte("bilibili.com\n"),
		"reject":  []byte("ads.example.com\n"),
		"private": []byte("full:router.local\n"),
		"cn-ip":   []byte(cnipData),
	}}
	sink := &fakeSink{}
	cfg := BuildConfig{LockPath: "upstream.lock", AIPath: "ai.json", WebRTCPath: "webrtc-guard.json", OutDir: "dist"}
	ports := BuildPorts{
		Lock:     &fakeLockReader{lock: lock},
		AI:       &fakeAIReader{rules: aiRules},
		WebRTC:   &fakeWebRTCReader{rules: webrtcRules},
		Source:   src,
		Emitter:  &fakeEmitter{},
		Sink:     sink,
		Manifest: &fakeManifest{},
	}
	if err := Build(cfg, ports); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(sink.written) == 0 {
		t.Fatal("no files written")
	}
	aiFile, ok := sink.written[filepath.Join("dist", "mihomo", "ai.list")]
	if !ok {
		t.Fatal("missing dist/mihomo/ai.list")
	}
	if !strings.Contains(string(aiFile), "+.anthropic.com") {
		t.Fatalf("ai.list missing anthropic.com suffix rule: %q", aiFile)
	}
}

func TestVerifyWithFakePorts(t *testing.T) {
	lock := port.Lock{
		SchemaVersion: 1,
		Sources: []port.LockEntry{
			{ID: "proxy", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "direct", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "reject", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "private", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
			{ID: "cn-ip", Repo: "r", Commit: "c", Path: "p", SHA256: "x"},
		},
	}
	aiRules := []routing.Rule{
		{Set: "ai", Kind: routing.MatchSuffix, Value: "anthropic.com", Action: routing.ActionProxy},
		{Set: "ai", Kind: routing.MatchExact, Value: "cdn.usefathom.com", Action: routing.ActionProxy},
	}
	webrtcRules := []routing.Rule{
		{Set: "webrtc-guard", Kind: routing.MatchPort, Port: 3478, Action: routing.ActionReject},
		{Set: "webrtc-guard", Kind: routing.MatchKeyword, Value: "stun", Action: routing.ActionReject},
	}
	p1, _ := netip.ParsePrefix("1.1.8.0/24")
	cnipData := fmt.Sprintf("%s\n", p1.String())
	src := &fakeSource{data: map[string][]byte{
		"proxy":   []byte("github.com\n"),
		"direct":  []byte("bilibili.com\n"),
		"reject":  []byte("ads.example.com\ncdn.usefathom.com\n"),
		"private": []byte("full:router.local\n"),
		"cn-ip":   []byte(cnipData),
	}}
	samples := []routing.Sample{
		{Host: "statsig.anthropic.com", Action: routing.ActionProxy, Set: "ai"},
		{Host: "cdn.usefathom.com", Action: routing.ActionProxy, Set: "ai"},
		{Host: "route-kit-unmatched.example", Action: routing.ActionProxy, Set: ""},
	}
	cfg := VerifyConfig{LockPath: "upstream.lock", AIPath: "ai.json", WebRTCPath: "webrtc-guard.json", SamplesPath: "samples.json"}
	ports := VerifyPorts{
		Lock:    &fakeLockReader{lock: lock},
		AI:      &fakeAIReader{rules: aiRules},
		WebRTC:  &fakeWebRTCReader{rules: webrtcRules},
		Source:  src,
		Samples: &fakeSamplesReader{samples: samples},
	}
	mismatches, err := Verify(cfg, ports)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(mismatches) != 0 {
		t.Fatalf("unexpected mismatches: %+v", mismatches)
	}
}
