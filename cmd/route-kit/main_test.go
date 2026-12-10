package main

import (
	"context"
	"errors"
	"testing"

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
