package routing

type Sample struct {
	Host   string
	Action Action
	Set    string
}

type Mismatch struct {
	Sample Sample
	Got    Decision
}

func Check(rs Ruleset, samples []Sample) []Mismatch {
	var out []Mismatch
	for _, s := range samples {
		got := rs.Resolve(s.Host)
		if got.Action != s.Action || got.Set != s.Set {
			out = append(out, Mismatch{Sample: s, Got: got})
		}
	}
	return out
}
