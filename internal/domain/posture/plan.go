package posture

import (
	"errors"
	"fmt"
)

const MinEgressSources = 2

var (
	ErrInsufficientEgress = errors.New("posture: fewer egress timezone sources than required")
	ErrEgressConflict     = errors.New("posture: egress timezone sources disagree")
)

type Observation struct {
	EgressZones      []string
	SystemZone       string
	AutoTimezone     bool
	LocationServices bool
}

type StepKind int

const (
	StepDisableAutoTimezone StepKind = iota + 1
	StepSetTimezone
	StepDisableLocation
)

func (k StepKind) String() string {
	switch k {
	case StepDisableAutoTimezone:
		return "disable-auto-timezone"
	case StepSetTimezone:
		return "set-timezone"
	case StepDisableLocation:
		return "disable-location"
	}
	return fmt.Sprintf("StepKind(%d)", int(k))
}

type Step struct {
	Kind StepKind
	From string
	To   string
}

type Plan struct {
	Target string
	Steps  []Step
}

func (p Plan) Empty() bool { return len(p.Steps) == 0 }

func NewPlan(o Observation) (Plan, error) {
	target, err := egressZone(o.EgressZones)
	if err != nil {
		return Plan{}, err
	}
	var steps []Step
	if o.AutoTimezone {
		steps = append(steps, Step{Kind: StepDisableAutoTimezone, From: "on", To: "off"})
	}
	if o.SystemZone != target {
		steps = append(steps, Step{Kind: StepSetTimezone, From: o.SystemZone, To: target})
	}
	if o.LocationServices {
		steps = append(steps, Step{Kind: StepDisableLocation, From: "on", To: "off"})
	}
	return Plan{Target: target, Steps: steps}, nil
}

func egressZone(zones []string) (string, error) {
	if len(zones) < MinEgressSources {
		return "", fmt.Errorf("%w: got %d, need %d", ErrInsufficientEgress, len(zones), MinEgressSources)
	}
	target := zones[0]
	for _, z := range zones {
		if z == "" {
			return "", fmt.Errorf("%w: a source returned no timezone", ErrInsufficientEgress)
		}
		if z != target {
			return "", fmt.Errorf("%w: %q vs %q", ErrEgressConflict, target, z)
		}
	}
	return target, nil
}
