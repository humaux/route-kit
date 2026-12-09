package app

import (
	"fmt"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type VerifyConfig struct {
	LockPath        string
	AIPath          string
	AIBlockPath     string
	WebRTCPath      string
	RejectExtraPath string
	SamplesPath     string
}

type VerifyPorts struct {
	Lock        port.LockReader
	AI          port.AIReader
	AIBlock     port.AIBlockReader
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

	setData := map[string][]byte{}
	for _, entry := range lock.Sources {
		data, err := ports.Source.Fetch(entry)
		if err != nil {
			return nil, fmt.Errorf("verify: fetch %s: %w", entry.ID, err)
		}
		setData[entry.ID] = data
	}

	var setRules []routing.SetRules
	for _, sd := range routing.Sets {
		switch sd.ID {
		case "ai-block":
			setRules = append(setRules, routing.SetRules{ID: "ai-block", Rules: aiBlockRules})
		case "ai":
			setRules = append(setRules, routing.SetRules{ID: "ai", Rules: aiRules})
		case "webrtc-guard":
			setRules = append(setRules, routing.SetRules{ID: "webrtc-guard", Rules: webrtcRules})
		case "cn-ip":
			data, ok := setData[sd.ID]
			if !ok {
				continue
			}
			cidrRules, err := routing.ParseCIDR(sd.ID, sd.Action, data)
			if err != nil {
				return nil, fmt.Errorf("verify: parse cn-ip: %w", err)
			}
			setRules = append(setRules, routing.SetRules{ID: sd.ID, Rules: cidrRules})
		default:
			data, ok := setData[sd.ID]
			if !ok {
				continue
			}
			pr := routing.ParseUpstream(sd.ID, sd.Action, data)
			rules := pr.Rules
			if sd.ID == "reject" && len(rejectExtraRules) > 0 {
				rules = append(rules, rejectExtraRules...)
			}
			setRules = append(setRules, routing.SetRules{ID: sd.ID, Rules: rules})
		}
	}

	rs := routing.Build(setRules)
	return routing.Check(rs, samples), nil
}
