package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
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
			doctorVerifyFlags(flags, &cfg)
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
