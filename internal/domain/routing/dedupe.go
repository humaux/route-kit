package routing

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
	kind := "suffix"
	if r.Kind == MatchExact {
		kind = "exact"
	}
	return [3]string{r.Set, kind, Normalize(r.Value)}
}
