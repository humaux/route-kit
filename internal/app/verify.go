package app

import (
	"fmt"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type VerifyConfig struct {
	LockPath    string
	AIPath      string
	SamplesPath string
}

type VerifyPorts struct {
	Lock    port.LockReader
	AI      port.AIReader
	Source  port.Source
	Samples port.SamplesReader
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
	return routing.Check(rs, samples), nil
}
