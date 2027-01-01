package application

import (
	"context"
	"errors"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type Repository interface {
	Create(context.Context, *domain.Event) error
	Get(context.Context, string) (*domain.Event, error)
	List(context.Context, int64) ([]domain.Event, error)
	Update(context.Context, string, func(*domain.Event) error) error
	Language(context.Context, int64) (string, error)
	SetLanguage(context.Context, int64, string) error
	ClaimEvent(ctx context.Context, token string, uid int64, name string, now time.Time, adminID int64) (*domain.Event, error)
}

type Scanner interface {
	Scan(context.Context, []byte) ([]domain.Item, error)
}

type CurrencyScanner interface {
	ScanCurrency(context.Context, []byte, string) ([]domain.Item, error)
}

var (
	ErrNotFound    = errors.New("event not found")
	ErrQuota       = errors.New("receipt scanner quota exhausted")
	ErrUnavailable = errors.New("receipt scanner is unavailable")
	ErrUnreadable  = errors.New("receipt is unreadable")
	ErrDenied      = errors.New("event access denied")
)

// ChatDraft is the receipt data passed from a chat preview to the Mini App.
type ChatDraft struct {
	Currency string
	Snapshot string
	UpdateID int64
	Lines    []domain.ReceiptLine
}
