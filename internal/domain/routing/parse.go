package routing

import (
	"bufio"
	"bytes"
	"strings"
)

type ParseResult struct {
	Rules   []Rule
	Skipped int
}

func ParseUpstream(set string, action Action, data []byte) ParseResult {
	var rules []Rule
	skipped := 0
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "keyword:") ||
			strings.HasPrefix(line, "regexp:") {
			skipped++
			continue
		}
		kind := MatchSuffix
		value := line
		if strings.HasPrefix(line, "full:") {
			kind = MatchExact
			value = strings.TrimPrefix(line, "full:")
		} else if strings.HasPrefix(line, "domain:") {
			kind = MatchSuffix
			value = strings.TrimPrefix(line, "domain:")
		}
		if idx := strings.IndexByte(value, '@'); idx >= 0 {
			value = strings.TrimSpace(value[:idx])
		}
		value = strings.TrimSpace(value)
		if value == "" {
			skipped++
			continue
		}
		rules = append(rules, Rule{
			Set:    set,
			Kind:   kind,
			Value:  value,
			Action: action,
		})
	}
	return ParseResult{Rules: rules, Skipped: skipped}
}
