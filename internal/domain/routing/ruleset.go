package routing

import "strings"

type MatchKind int

const (
	MatchExact MatchKind = iota + 1
	MatchSuffix
)

type Rule struct {
	Set    string
	Kind   MatchKind
	Value  string
	Action Action
}

type Ruleset struct {
	Rules []Rule
	Final Action
}

type Decision struct {
	Action Action
	Set    string
	Rule   Rule
	Final  bool
}

func Normalize(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

func (r Rule) Matches(host string) bool {
	h, v := Normalize(host), Normalize(r.Value)
	if h == "" || v == "" {
		return false
	}
	switch r.Kind {
	case MatchExact:
		return h == v
	case MatchSuffix:
		return h == v || strings.HasSuffix(h, "."+v)
	}
	return false
}

func (rs Ruleset) Resolve(host string) Decision {
	for _, r := range rs.Rules {
		if r.Matches(host) {
			return Decision{Action: r.Action, Set: r.Set, Rule: r}
		}
	}
	return Decision{Action: rs.Final, Final: true}
}
