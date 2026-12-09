package mihomo

import (
	"bytes"
	"sort"

	"github.com/humaux/route-kit/internal/domain/routing"
)

func Emit(rules []routing.Rule) []byte {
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
	return FileName(setID), Emit(rules)
}
