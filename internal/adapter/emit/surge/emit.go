package surge

import (
	"bytes"
	"fmt"
	"sort"

	"github.com/humaux/route-kit/internal/domain/routing"
)

func EmitDomainSet(rules []routing.Rule) []byte {
	seen := make(map[string]struct{}, len(rules))
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		switch r.Kind {
		case routing.MatchSuffix:
			v := routing.Normalize(r.Value)
			if v == "" {
				continue
			}
			line := "." + v
			if _, ok := seen[line]; ok {
				continue
			}
			seen[line] = struct{}{}
			lines = append(lines, line)
		case routing.MatchExact:
			v := routing.Normalize(r.Value)
			if v == "" {
				continue
			}
			if _, ok := seen[v]; ok {
				continue
			}
			seen[v] = struct{}{}
			lines = append(lines, v)
		case routing.MatchKeyword, routing.MatchCIDR, routing.MatchPort:
			continue
		}
	}
	sort.Strings(lines)
	var buf bytes.Buffer
	for _, l := range lines {
		buf.WriteString(l)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

func EmitRuleSet(setID string, rules []routing.Rule) []byte {
	seen := make(map[string]struct{}, len(rules))
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		var line string
		switch r.Kind {
		case routing.MatchSuffix:
			v := routing.Normalize(r.Value)
			if v == "" {
				continue
			}
			line = "DOMAIN-SUFFIX," + v
		case routing.MatchExact:
			v := routing.Normalize(r.Value)
			if v == "" {
				continue
			}
			line = "DOMAIN," + v
		case routing.MatchCIDR:
			c := r.CIDR
			if c.Addr().Is4() {
				line = fmt.Sprintf("IP-CIDR,%s,no-resolve", c.String())
			} else {
				line = fmt.Sprintf("IP-CIDR6,%s,no-resolve", c.String())
			}
		case routing.MatchPort:
			line = fmt.Sprintf("DEST-PORT,%d", r.Port)
		case routing.MatchKeyword:
			line = "DOMAIN-KEYWORD," + r.Value
		}
		if line == "" {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		lines = append(lines, line)
	}
	sort.Strings(lines)
	var buf bytes.Buffer
	for _, l := range lines {
		buf.WriteString(l)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

func FileNameDomainSet(setID string) string {
	return "surge/" + setID + ".txt"
}

func FileNameRuleSet(setID string) string {
	return "surge/" + setID + ".list"
}

func isDomainOnly(setID string) bool {
	switch setID {
	case "cn-ip", "webrtc-guard", "ai-ip":
		return false
	}
	return true
}

type SurgeEmitter struct{}

func NewEmitter() *SurgeEmitter { return &SurgeEmitter{} }

func (s *SurgeEmitter) Emit(setID string, rules []routing.Rule) (string, []byte) {
	if isDomainOnly(setID) {
		return FileNameDomainSet(setID), EmitDomainSet(rules)
	}
	return FileNameRuleSet(setID), EmitRuleSet(setID, rules)
}
