package app

import (
	"fmt"
	"path/filepath"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type BuildConfig struct {
	LockPath string
	AIPath   string
	OutDir   string
}

type BuildPorts struct {
	Lock     port.LockReader
	AI       port.AIReader
	Source   port.Source
	Emitter  port.Emitter
	Sink     port.Sink
	Manifest port.ManifestWriter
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
		if sd.ID == "ai" {
			setRules = append(setRules, routing.SetRules{ID: "ai", Rules: aiRules})
			continue
		}
		data, ok := setData[sd.ID]
		if !ok {
			continue
		}
		pr := routing.ParseUpstream(sd.ID, sd.Action, data)
		setRules = append(setRules, routing.SetRules{ID: sd.ID, Rules: pr.Rules})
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
		name, content := ports.Emitter.Emit(sd.ID, rules)
		absName := filepath.Join(cfg.OutDir, name)
		outputs[name] = content
		if err := ports.Sink.Write(absName, content); err != nil {
			return fmt.Errorf("build: write %s: %w", absName, err)
		}
	}

	if err := ports.Manifest.WriteManifest(cfg.OutDir, cfg.LockPath, outputs); err != nil {
		return fmt.Errorf("build: manifest: %w", err)
	}
	return nil
}
