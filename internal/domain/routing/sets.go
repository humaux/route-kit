package routing

type SetDef struct {
	ID     string
	Action Action
}

var Sets = []SetDef{
	{ID: "private", Action: ActionDirect},
	{ID: "webrtc-guard", Action: ActionReject},
	{ID: "ai-block", Action: ActionReject},
	{ID: "ai", Action: ActionProxy},
	{ID: "ai-ip", Action: ActionProxy},
	{ID: "reject", Action: ActionReject},
	{ID: "proxy", Action: ActionProxy},
	{ID: "direct", Action: ActionDirect},
	{ID: "cn-ip", Action: ActionDirect},
}

const FinalAction = ActionProxy
