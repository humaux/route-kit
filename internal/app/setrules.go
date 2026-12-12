package app

import (
	"fmt"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type setInputs struct {
	AI          []routing.Rule
	AIBlock     []routing.Rule
	AIIP        []routing.Rule
	WebRTC      []routing.Rule
	RejectExtra []routing.Rule
}

func assembleSetRules(prefix string, lock port.Lock, src port.Source, in setInputs) ([]routing.SetRules, error) {
	setData := map[string][]byte{}
	for _, entry := range lock.Sources {
		data, err := src.Fetch(entry)
		if err != nil {
			return nil, &ruleInputError{hint: "could not fetch pinned upstream from --lock", cause: fmt.Errorf("%s: fetch %s: %w", prefix, entry.ID, err)}
		}
		setData[entry.ID] = data
	}

	var setRules []routing.SetRules
	for _, sd := range routing.Sets {
		switch sd.ID {
		case "ai-block":
			setRules = append(setRules, routing.SetRules{ID: "ai-block", Rules: in.AIBlock})
		case "ai":
			setRules = append(setRules, routing.SetRules{ID: "ai", Rules: in.AI})
		case "ai-ip":
			setRules = append(setRules, routing.SetRules{ID: "ai-ip", Rules: in.AIIP})
		case "webrtc-guard":
			setRules = append(setRules, routing.SetRules{ID: "webrtc-guard", Rules: in.WebRTC})
		case "cn-ip":
			data, ok := setData[sd.ID]
			if !ok {
				continue
			}
			cidrRules, err := routing.ParseCIDR(sd.ID, sd.Action, data)
			if err != nil {
				return nil, &ruleInputError{hint: "could not parse upstream cn-ip", cause: fmt.Errorf("%s: parse cn-ip: %w", prefix, err)}
			}
			for _, aiRule := range in.AIIP {
				if aiRule.Kind != routing.MatchCIDR {
					continue
				}
				for _, cnRule := range cidrRules {
					if cnRule.Kind == routing.MatchCIDR && aiRule.CIDR.Overlaps(cnRule.CIDR) {
						return nil, &ruleInputError{
							hint:  "--ai-ip overlaps upstream cn-ip",
							cause: fmt.Errorf("%s: ai-ip %s overlaps cn-ip %s", prefix, aiRule.CIDR, cnRule.CIDR),
						}
					}
				}
			}
			setRules = append(setRules, routing.SetRules{ID: sd.ID, Rules: cidrRules})
		default:
			data, ok := setData[sd.ID]
			if !ok {
				continue
			}
			pr := routing.ParseUpstream(sd.ID, sd.Action, data)
			rules := pr.Rules
			if sd.ID == "reject" && len(in.RejectExtra) > 0 {
				rules = append(rules, in.RejectExtra...)
			}
			setRules = append(setRules, routing.SetRules{ID: sd.ID, Rules: rules})
		}
	}
	return setRules, nil
}
