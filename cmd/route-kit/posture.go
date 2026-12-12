package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/humaux/route-kit/internal/domain/posture"
)

type postureProgress struct {
	in            io.Reader
	out           io.Writer
	terminal, yes bool
	backup        string
	force         bool
}

func (p postureProgress) Confirm(plan posture.Plan) error {
	var preview strings.Builder
	fmt.Fprintf(&preview, "Backup: %q\n", p.backup)
	if p.force {
		preview.WriteString("--force will replace any existing backup.\n")
	}
	preview.WriteString("System changes that may require administrator privileges:\n")
	for _, s := range plan.Steps {
		fmt.Fprintf(&preview, "  %s (%q -> %q)\n", s.Kind, s.From, s.To)
	}
	if p.terminal {
		return confirmChanges(p.in, p.out, preview.String())
	}
	if _, err := io.WriteString(p.out, preview.String()); err != nil {
		return fmt.Errorf("could not display system changes: %w", err)
	}
	if !p.yes {
		return errors.New("stdin is not a terminal, pass --apply --yes to confirm system changes")
	}
	return nil
}

func (p postureProgress) ReportStep(s posture.Step, outcome error) error {
	status := "applied"
	if outcome != nil {
		status = "failed (changes may be partial)"
	}
	_, err := fmt.Fprintf(p.out, "%s: %s (%q -> %q)\n", status, s.Kind, s.From, s.To)
	return err
}
