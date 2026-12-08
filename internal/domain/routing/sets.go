package routing

type SetDef struct {
	ID     string
	Action Action
}

var Sets = []SetDef{
	{ID: "private", Action: ActionDirect},
	{ID: "ai", Action: ActionProxy},
	{ID: "reject", Action: ActionReject},
	{ID: "proxy", Action: ActionProxy},
	{ID: "direct", Action: ActionDirect},
}

const FinalAction = ActionProxy
