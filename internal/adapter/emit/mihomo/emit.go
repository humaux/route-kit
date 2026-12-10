package mihomo

import (
	"bytes"
	"fmt"
	"sort"

	"github.com/humaux/route-kit/internal/domain/routing"
)

func EmitDomain(rules []routing.Rule) []byte {
	seen := make(map[string]struct{}, len(rules))
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		v := routing.Normalize(r.Value)
		if v == "" {
			continue
		}
		var line string
		switch r.Kind {
		case routing.MatchSuffix:
			line = "+." + v
		case routing.MatchExact:
			line = v
		case routing.MatchKeyword, routing.MatchCIDR, routing.MatchPort:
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

func Emit(rules []routing.Rule) []byte {
	return EmitDomain(rules)
}

func EmitIPCIDR(rules []routing.Rule) []byte {
	seen := make(map[string]struct{}, len(rules))
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		switch r.Kind {
		case routing.MatchCIDR:
			line := r.CIDR.String()
			if _, ok := seen[line]; ok {
				continue
			}
			seen[line] = struct{}{}
			lines = append(lines, line)
		case routing.MatchExact, routing.MatchSuffix, routing.MatchKeyword, routing.MatchPort:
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

func EmitClassical(rules []routing.Rule) []byte {
	seen := make(map[string]struct{}, len(rules))
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		var line string
		switch r.Kind {
		case routing.MatchPort:
			line = fmt.Sprintf("DST-PORT,%d", r.Port)
		case routing.MatchKeyword:
			line = "DOMAIN-KEYWORD," + r.Value
		case routing.MatchSuffix:
			line = "DOMAIN-SUFFIX," + routing.Normalize(r.Value)
		case routing.MatchExact:
			line = "DOMAIN," + routing.Normalize(r.Value)
		case routing.MatchCIDR:
			c := r.CIDR
			if c.Addr().Is4() {
				line = fmt.Sprintf("IP-CIDR,%s", c.String())
			} else {
				line = fmt.Sprintf("IP-CIDR6,%s", c.String())
			}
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

func FileName(setID string) string {
	return "mihomo/" + setID + ".list"
}

type MihomoEmitter struct{}

func NewEmitter() *MihomoEmitter { return &MihomoEmitter{} }

func (m *MihomoEmitter) Emit(setID string, rules []routing.Rule) (string, []byte) {
	switch setID {
	case "cn-ip", "ai-ip":
		return FileName(setID), EmitIPCIDR(rules)
	case "webrtc-guard":
		return FileName(setID), EmitClassical(rules)
	}
	return FileName(setID), EmitDomain(rules)
}
