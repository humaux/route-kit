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
	AIIPPath        string
	WebRTCPath      string
	RejectExtraPath string
	OutDir          string
}

type BuildPorts struct {
	Lock        port.LockReader
	AI          port.AIReader
	AIBlock     port.AIBlockReader
	AIIP        port.AIIPReader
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
	var aiIPRules []routing.Rule
	if cfg.AIIPPath != "" && ports.AIIP != nil {
		aiIPRules, err = ports.AIIP.ReadAIIP(cfg.AIIPPath)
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

	setRules, err := assembleSetRules("build", lock, ports.Source, setInputs{AI: aiRules, AIBlock: aiBlockRules, AIIP: aiIPRules, WebRTC: webrtcRules, RejectExtra: rejectExtraRules})
	if err != nil {
		return err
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
