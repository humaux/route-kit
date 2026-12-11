package main

import (
	"errors"
	"testing"
)

func TestValidateClaudeFlagsRejectsSkipWithYes(t *testing.T) {
	skip, yes := true, true
	err := validateClaudeFlags(claudeFlags{skipCheck: &skip, yes: &yes})
	if !errors.Is(err, errFlagConflict) {
		t.Fatalf("err = %v, want errFlagConflict", err)
	}
}

func TestValidateClaudeFlagsAllowsSkipWithoutYes(t *testing.T) {
	skip, yes := true, false
	if err := validateClaudeFlags(claudeFlags{skipCheck: &skip, yes: &yes}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestValidateClaudeFlagsAllowsYesWithoutSkip(t *testing.T) {
	skip, yes := false, true
	if err := validateClaudeFlags(claudeFlags{skipCheck: &skip, yes: &yes}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}
