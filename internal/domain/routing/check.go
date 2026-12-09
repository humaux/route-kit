package routing

import "net/netip"

type Sample struct {
	Host   string
	IP     netip.Addr
	Port   uint16
	Action Action
	Set    string
	Note   string
}

type Mismatch struct {
	Sample Sample
	Got    Decision
}

func Check(rs Ruleset, samples []Sample) []Mismatch {
	var out []Mismatch
	for _, s := range samples {
		req := Request{Host: s.Host, IP: s.IP, Port: s.Port}
		got := rs.ResolveRequest(req)
		if got.Action != s.Action || got.Set != s.Set {
			out = append(out, Mismatch{Sample: s, Got: got})
		}
	}
	return out
}
