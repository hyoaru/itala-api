package ledger

import (
	"context"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type ListActivityRequest struct {
	UserID string
	Limit  int32
	Cursor *string
}

type ListActivityResponse struct {
	Summaries  []entity.TransactionSummary
	NextCursor *string
}

type ListActivity struct {
	transactionRepository port.TransactionRepository
}

func NewListActivity(transactionRepository port.TransactionRepository) *ListActivity {
	return &ListActivity{transactionRepository: transactionRepository}
}

func (u *ListActivity) Execute(ctx context.Context, request ListActivityRequest) (ListActivityResponse, error) {
	if request.Limit < 1 || request.Limit > 40 {
		return ListActivityResponse{}, entity.ErrInvalidLimit
	}

	if request.Cursor != nil {
		if _, err := port.DecodeCursor(*request.Cursor); err != nil {
			return ListActivityResponse{}, err
		}
	}

	page, err := u.transactionRepository.ListSummaries(ctx, request.UserID, port.TransactionSummaryQuery{
		Limit:  request.Limit,
		Cursor: request.Cursor,
	})
	if err != nil {
		return ListActivityResponse{}, err
	}

	return ListActivityResponse{
		Summaries:  page.Summaries,
		NextCursor: page.NextCursor,
	}, nil
}
