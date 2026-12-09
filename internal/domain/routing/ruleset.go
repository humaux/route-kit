package routing

import (
	"net/netip"
	"strings"
)

type MatchKind int

const (
	MatchExact MatchKind = iota + 1
	MatchSuffix
	MatchKeyword
	MatchCIDR
	MatchPort
)

type Rule struct {
	Set    string
	Kind   MatchKind
	Value  string
	CIDR   netip.Prefix
	Port   uint16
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

type Request struct {
	Host string
	IP   netip.Addr
	Port uint16
}

func Normalize(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

func (r Rule) Matches(host string) bool {
	req := Request{Host: host}
	return r.MatchRequest(req)
}

func (r Rule) MatchRequest(req Request) bool {
	switch r.Kind {
	case MatchExact:
		h, v := Normalize(req.Host), Normalize(r.Value)
		if h == "" || v == "" {
			return false
		}
		return h == v
	case MatchSuffix:
		h, v := Normalize(req.Host), Normalize(r.Value)
		if h == "" || v == "" {
			return false
		}
		return h == v || strings.HasSuffix(h, "."+v)
	case MatchKeyword:
		h := Normalize(req.Host)
		if h == "" || r.Value == "" {
			return false
		}
		return strings.Contains(h, strings.ToLower(r.Value))
	case MatchCIDR:
		if !req.IP.IsValid() {
			return false
		}
		return r.CIDR.Contains(req.IP)
	case MatchPort:
		if req.Port == 0 {
			return false
		}
		return req.Port == r.Port
	}
	return false
}

func (rs Ruleset) ResolveRequest(req Request) Decision {
	for _, r := range rs.Rules {
		if r.MatchRequest(req) {
			return Decision{Action: r.Action, Set: r.Set, Rule: r}
		}
	}
	return Decision{Action: rs.Final, Final: true}
}

func (rs Ruleset) Resolve(host string) Decision {
	return rs.ResolveRequest(Request{Host: host})
}
