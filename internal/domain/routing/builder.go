package routing

type SetRules struct {
	ID    string
	Rules []Rule
}

func Build(sets []SetRules) Ruleset {
	var all []Rule
	for _, sd := range Sets {
		for _, sr := range sets {
			if sr.ID != sd.ID {
				continue
			}
			all = append(all, Dedupe(sr.Rules)...)
			break
		}
	}
	return Ruleset{Rules: all, Final: FinalAction}
}
