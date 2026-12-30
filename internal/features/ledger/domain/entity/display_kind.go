package ledger

type DisplayKind string

const (
	DisplayKindExpense  DisplayKind = "expense"
	DisplayKindIncome   DisplayKind = "income"
	DisplayKindTransfer DisplayKind = "transfer"
	DisplayKindSplit    DisplayKind = "split"
)
