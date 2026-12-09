package routing

import (
	"bufio"
	"bytes"
	"fmt"
	"net/netip"
	"strings"
)

func ParseCIDR(set string, action Action, data []byte) ([]Rule, error) {
	var rules []Rule
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		prefix, err := netip.ParsePrefix(line)
		if err != nil {
			return nil, fmt.Errorf("parseCIDR %s line %d: invalid CIDR %q: %w", set, lineNum, line, err)
		}
		rules = append(rules, Rule{
			Set:    set,
			Kind:   MatchCIDR,
			CIDR:   prefix,
			Action: action,
		})
	}
	return rules, nil
}
