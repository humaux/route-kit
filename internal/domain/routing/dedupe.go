package routing

import (
	"fmt"
	"strings"
)

func Dedupe(rules []Rule) []Rule {
	seen := make(map[[3]string]struct{}, len(rules))
	out := make([]Rule, 0, len(rules))
	for _, r := range rules {
		k := ruleKey(r)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, r)
	}
	return out
}

func ruleKey(r Rule) [3]string {
	switch r.Kind {
	case MatchExact:
		return [3]string{r.Set, "exact", Normalize(r.Value)}
	case MatchSuffix:
		return [3]string{r.Set, "suffix", Normalize(r.Value)}
	case MatchKeyword:
		return [3]string{r.Set, "keyword", strings.ToLower(r.Value)}
	case MatchCIDR:
		return [3]string{r.Set, "cidr", r.CIDR.String()}
	case MatchPort:
		return [3]string{r.Set, "port", fmt.Sprintf("%d", r.Port)}
	}
	return [3]string{r.Set, "unknown", r.Value}
}
