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

func Verify(cfg VerifyConfig, ports VerifyPorts) ([]routing.Mismatch, error) {
	lock, err := ports.Lock.ReadLock(cfg.LockPath)
	if err != nil {
		return nil, err
	}
	aiRules, err := ports.AI.ReadAI(cfg.AIPath)
	if err != nil {
		return nil, err
	}
	var aiBlockRules []routing.Rule
	if cfg.AIBlockPath != "" && ports.AIBlock != nil {
		aiBlockRules, err = ports.AIBlock.ReadAIBlock(cfg.AIBlockPath)
		if err != nil {
			return nil, err
		}
	}
	var aiIPRules []routing.Rule
	if cfg.AIIPPath != "" && ports.AIIP != nil {
		aiIPRules, err = ports.AIIP.ReadAIIP(cfg.AIIPPath)
		if err != nil {
			return nil, err
		}
	}
	webrtcRules, err := ports.WebRTC.ReadWebRTC(cfg.WebRTCPath)
	if err != nil {
		return nil, err
	}
	var rejectExtraRules []routing.Rule
	if cfg.RejectExtraPath != "" && ports.RejectExtra != nil {
		rejectExtraRules, err = ports.RejectExtra.ReadRejectExtra(cfg.RejectExtraPath)
		if err != nil {
			return nil, err
		}
	}
	samples, err := ports.Samples.ReadSamples(cfg.SamplesPath)
	if err != nil {
		return nil, err
	}

	setRules, err := assembleSetRules("verify", lock, ports.Source, setInputs{AI: aiRules, AIBlock: aiBlockRules, AIIP: aiIPRules, WebRTC: webrtcRules, RejectExtra: rejectExtraRules})
	if err != nil {
		return nil, err
	}
	rs := routing.Build(setRules)
	return routing.Check(rs, samples), nil
}
