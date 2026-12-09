package multi

import (
	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

type singleEmitter interface {
	Emit(setID string, rules []routing.Rule) (string, []byte)
}

type Multi struct {
	emitters []singleEmitter
}

func New(emitters ...singleEmitter) *Multi {
	return &Multi{emitters: emitters}
}

func (m *Multi) Emit(setID string, rules []routing.Rule) []port.EmitOutput {
	var out []port.EmitOutput
	for _, e := range m.emitters {
		name, data := e.Emit(setID, rules)
		out = append(out, port.EmitOutput{Name: name, Data: data})
	}
	return out
}
