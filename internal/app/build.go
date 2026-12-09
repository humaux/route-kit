package app

import (
	"fmt"
	"path/filepath"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type BuildConfig struct {
	LockPath        string
	AIPath          string
	AIBlockPath     string
	WebRTCPath      string
	RejectExtraPath string
	OutDir          string
}

type BuildPorts struct {
	Lock        port.LockReader
	AI          port.AIReader
	AIBlock     port.AIBlockReader
	WebRTC      port.WebRTCReader
	RejectExtra port.RejectExtraReader
	Source      port.Source
	Emitter     port.Emitter
	Bundle      port.BundleEmitter
	Sink        port.Sink
	Manifest    port.ManifestWriter
}

func Build(cfg BuildConfig, ports BuildPorts) error {
	lock, err := ports.Lock.ReadLock(cfg.LockPath)
	if err != nil {
		return err
	}
	aiRules, err := ports.AI.ReadAI(cfg.AIPath)
	if err != nil {
		return err
	}
	var aiBlockRules []routing.Rule
	if cfg.AIBlockPath != "" && ports.AIBlock != nil {
		aiBlockRules, err = ports.AIBlock.ReadAIBlock(cfg.AIBlockPath)
		if err != nil {
			return err
		}
	}
	webrtcRules, err := ports.WebRTC.ReadWebRTC(cfg.WebRTCPath)
	if err != nil {
		return err
	}
	var rejectExtraRules []routing.Rule
	if cfg.RejectExtraPath != "" && ports.RejectExtra != nil {
		rejectExtraRules, err = ports.RejectExtra.ReadRejectExtra(cfg.RejectExtraPath)
		if err != nil {
			return err
		}
	}

	setData := map[string][]byte{}
	for _, entry := range lock.Sources {
		data, err := ports.Source.Fetch(entry)
		if err != nil {
			return err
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
				return fmt.Errorf("build: parse cn-ip: %w", err)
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

	outputs := map[string][]byte{}
	for _, sd := range routing.Sets {
		var rules []routing.Rule
		for _, r := range rs.Rules {
			if r.Set == sd.ID {
				rules = append(rules, r)
			}
		}
		for _, out := range ports.Emitter.Emit(sd.ID, rules) {
			absName := filepath.Join(cfg.OutDir, out.Name)
			outputs[out.Name] = out.Data
			if err := ports.Sink.Write(absName, out.Data); err != nil {
				return fmt.Errorf("build: write %s: %w", absName, err)
			}
		}
	}

	if ports.Bundle != nil {
		bySet := make(map[string][]routing.Rule, len(routing.Sets))
		for _, r := range rs.Rules {
			bySet[r.Set] = append(bySet[r.Set], r)
		}
		bundle, err := ports.Bundle.EmitBundle(bySet)
		if err != nil {
			return fmt.Errorf("build: bundle: %w", err)
		}
		for _, out := range bundle {
			absName := filepath.Join(cfg.OutDir, out.Name)
			outputs[out.Name] = out.Data
			if err := ports.Sink.Write(absName, out.Data); err != nil {
				return fmt.Errorf("build: write %s: %w", absName, err)
			}
		}
	}

	if err := ports.Manifest.WriteManifest(cfg.OutDir, cfg.LockPath, outputs); err != nil {
		return fmt.Errorf("build: manifest: %w", err)
	}
	return nil
}
