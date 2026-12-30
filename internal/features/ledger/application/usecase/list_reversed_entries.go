package ledger

import (
	"context"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type ListReversedEntriesRequest struct {
	UserID string
	Limit  int32
	Cursor *string
}

type ListReversedEntriesResponse struct {
	Rows       []entity.ReversedRow
	NextCursor *string
}

type ListReversedEntries struct {
	transactionRepository port.TransactionRepository
}

func NewListReversedEntries(transactionRepository port.TransactionRepository) *ListReversedEntries {
	return &ListReversedEntries{transactionRepository: transactionRepository}
}

func (u *ListReversedEntries) Execute(
	ctx context.Context,
	request ListReversedEntriesRequest,
) (ListReversedEntriesResponse, error) {
	if request.Limit < 1 || request.Limit > 40 {
		return ListReversedEntriesResponse{}, entity.ErrInvalidLimit
	}

	if request.Cursor != nil {
		if _, err := port.DecodeCursor(*request.Cursor); err != nil {
			return ListReversedEntriesResponse{}, err
		}
	}

	page, err := u.transactionRepository.ListReversedEntries(ctx, request.UserID, port.ReversedEntryQuery{
		Limit:  request.Limit,
		Cursor: request.Cursor,
	})
	if err != nil {
		return ListReversedEntriesResponse{}, err
	}

	rows := make([]entity.ReversedRow, 0, len(page.Entries)*2)
	for _, entry := range page.Entries {
		rows = append(rows, entry.Rows()...)
	}

	return ListReversedEntriesResponse{
		Rows:       rows,
		NextCursor: page.NextCursor,
	}, nil
}
