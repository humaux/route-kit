package routing

import "fmt"

type Action int

const (
	ActionDirect Action = iota + 1
	ActionProxy
	ActionReject
)

func (a Action) String() string {
	switch a {
	case ActionDirect:
		return "DIRECT"
	case ActionProxy:
		return "PROXY"
	case ActionReject:
		return "REJECT"
	}
	return fmt.Sprintf("Action(%d)", int(a))
}

func (a Action) Valid() bool {
	switch a {
	case ActionDirect, ActionProxy, ActionReject:
		return true
	}
	return false
}
