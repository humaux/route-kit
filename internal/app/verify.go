package app

import (
	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type VerifyConfig struct {
	LockPath        string
	AIPath          string
	AIBlockPath     string
	AIIPPath        string
	WebRTCPath      string
	RejectExtraPath string
	SamplesPath     string
}

type VerifyPorts struct {
	Lock        port.LockReader
	AI          port.AIReader
	AIBlock     port.AIBlockReader
	AIIP        port.AIIPReader
	WebRTC      port.WebRTCReader
	RejectExtra port.RejectExtraReader
	Source      port.Source
	Samples     port.SamplesReader
}

// Keep detailed errors for verify, but expose only a fixed hint to doctor.
type verifyFailure struct {
	hint  string
	cause error
}

func (e *verifyFailure) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.hint
}

func (e *verifyFailure) Unwrap() error { return e.cause }

func Verify(cfg VerifyConfig, ports VerifyPorts) ([]routing.Mismatch, error) {
	lock, err := ports.Lock.ReadLock(cfg.LockPath)
	if err != nil {
		return nil, &verifyFailure{hint: "could not load --lock", cause: err}
	}
	aiRules, err := ports.AI.ReadAI(cfg.AIPath)
	if err != nil {
		return nil, &verifyFailure{hint: "could not load --ai", cause: err}
	}
	var aiBlockRules []routing.Rule
	if cfg.AIBlockPath != "" && ports.AIBlock != nil {
		aiBlockRules, err = ports.AIBlock.ReadAIBlock(cfg.AIBlockPath)
		if err != nil {
			return nil, &verifyFailure{hint: "could not load --ai-block", cause: err}
		}
	}
	var aiIPRules []routing.Rule
	if cfg.AIIPPath != "" && ports.AIIP != nil {
		aiIPRules, err = ports.AIIP.ReadAIIP(cfg.AIIPPath)
		if err != nil {
			return nil, &verifyFailure{hint: "could not load --ai-ip", cause: err}
		}
	}
	webrtcRules, err := ports.WebRTC.ReadWebRTC(cfg.WebRTCPath)
	if err != nil {
		return nil, &verifyFailure{hint: "could not load --webrtc", cause: err}
	}
	var rejectExtraRules []routing.Rule
	if cfg.RejectExtraPath != "" && ports.RejectExtra != nil {
		rejectExtraRules, err = ports.RejectExtra.ReadRejectExtra(cfg.RejectExtraPath)
		if err != nil {
			return nil, &verifyFailure{hint: "could not load --reject-extra", cause: err}
		}
	}
	samples, err := ports.Samples.ReadSamples(cfg.SamplesPath)
	if err != nil {
		return nil, &verifyFailure{hint: "could not load --samples", cause: err}
	}
	if len(samples) == 0 {
		return nil, &verifyFailure{hint: "--samples must contain at least one sample"}
	}

	setRules, err := assembleSetRules("verify", lock, ports.Source, setInputs{AI: aiRules, AIBlock: aiBlockRules, AIIP: aiIPRules, WebRTC: webrtcRules, RejectExtra: rejectExtraRules})
	if err != nil {
		return nil, &verifyFailure{hint: "could not assemble rules from the pinned upstreams", cause: err}
	}
	rs := routing.Build(setRules)
	return routing.Check(rs, samples), nil
}
