package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/humaux/route-kit/internal/domain/posture"
)

func TestPostureConfirmation(t *testing.T) {
	plan := posture.Plan{Steps: []posture.Step{
		{Kind: posture.StepDisableAutoTimezone, From: "on", To: "off"},
		{Kind: posture.StepSetTimezone, From: "Asia/Shanghai", To: "UTC"},
	}}
	for _, tc := range []struct {
		name, input           string
		terminal, yes, accept bool
	}{
		{"terminal", "CONFIRM\r\n", true, false, true},
		{"yes still prompts", "no\n", true, true, false},
		{"incomplete", "CONFIRM", true, false, false},
		{"pipe cannot reply", "CONFIRM\n", false, false, false},
		{"explicit automation", "", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			p := postureProgress{in: strings.NewReader(tc.input), out: &out, terminal: tc.terminal, yes: tc.yes, force: true, backup: "example.json"}
			err := p.Confirm(plan)
			if (err == nil) != tc.accept {
				t.Fatalf("err=%v accept=%v", err, tc.accept)
			}
			before, _, prompted := strings.Cut(out.String(), "type CONFIRM")
			if prompted != tc.terminal {
				t.Fatalf("unexpected prompt: %q", out.String())
			}
			for _, want := range []string{"example.json", "--force", "administrator", "disable-auto-timezone (\"on\" -> \"off\")", "set-timezone (\"Asia/Shanghai\" -> \"UTC\")"} {
				if !strings.Contains(before, want) {
					t.Errorf("%q missing before confirmation: %q", want, before)
				}
			}
		})
	}
}

func TestPostureStepLog(t *testing.T) {
	var out bytes.Buffer
	p := postureProgress{out: &out}
	s := posture.Step{Kind: posture.StepSetTimezone, From: "Asia/Shanghai", To: "UTC"}
	if err := p.ReportStep(s, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.ReportStep(s, errors.New("fixture")); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "applied: set-timezone (\"Asia/Shanghai\" -> \"UTC\")\nfailed (changes may be partial): set-timezone (\"Asia/Shanghai\" -> \"UTC\")\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
