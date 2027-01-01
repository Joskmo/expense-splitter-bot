package telegram

import "github.com/Joskmo/expense-splitter-bot/internal/domain"

// Draft is the receipt data passed from a chat preview to the Mini App.
type Draft struct {
	Currency string
	Snapshot string
	UpdateID int64
	Lines    []domain.ReceiptLine
}
