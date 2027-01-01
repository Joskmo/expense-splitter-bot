package miniapp

import (
	"strconv"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const miniWriteAmountCap int64 = 1_000_000_000_000

func (r request) miniWriteSave(e *domain.Event, in MiniInput, chat *telegram.Draft, now time.Time) (int64, error) {
	if err := miniWriteSnapshot(e, in); err != nil {
		return 0, err
	}
	if in.Number < 0 || (in.Number != 0 && chat != nil) {
		return 0, MiniError("invalid")
	}
	var key string
	var seats []int
	if in.Number == 0 {
		if in.Version != 0 {
			return 0, MiniError("stale")
		}
		if !application.ValidRequestID(in.RequestID) {
			return 0, MiniError("invalid")
		}
		key = r.miniWriteKey(in.RequestID)
		if chat != nil {
			if chat.Currency != e.CurrencyCode() {
				return 0, MiniError("currency")
			}
			if chat.Snapshot != application.Snapshot(e) {
				return 0, MiniError("stale")
			}
			if len(in.Lines) != len(chat.Lines) {
				return 0, MiniError("invalid")
			}
			if chat.UpdateID <= 0 {
				return 0, MiniError("stale")
			}
			// Use the original photo's key so web and chat cannot both record it.
			key = strconv.FormatInt(chat.UpdateID, 10)
		}
		seats = miniSeats(e)
	} else {
		x, err := r.miniWriteExpenseAt(e, in)
		if err != nil {
			return 0, err
		}
		if x.Deleted {
			return 0, MiniError("stale")
		}
		if !x.IsReceipt() {
			return 0, MiniError("invalid")
		}
		key, seats = x.Key, x.Seats
	}
	comment := strings.TrimSpace(in.Comment)
	if comment == "" {
		comment = r.m.ReceiptComment
	}
	draft, err := miniWriteReceiptDraft(comment, in.Lines, len(seats))
	if err != nil {
		return 0, err
	}
	if in.Number == 0 {
		return draft.Amount, r.Actor.Post(e, application.Entry{
			Key:      key,
			Currency: in.Currency,
			Snapshot: in.Token,
			Draft:    draft,
			At:       now,
		})
	}
	return draft.Amount, miniWriteExpenseError(e.Revise(r.ID, key, in.Version, draft, now))
}

func miniWriteReceiptDraft(comment string, lines []MiniLine, seatCount int) (domain.ExpenseDraft, error) {
	invalid := MiniError("invalid")
	if len(lines) == 0 || len(lines) > 80 {
		return domain.ExpenseDraft{}, invalid
	}
	draft := domain.ExpenseDraft{Comment: comment, Lines: make([]domain.ReceiptLine, 0, len(lines))}
	remaining := miniWriteAmountCap
	for _, line := range lines {
		if line.Amount < 1 || line.Amount > remaining || line.Quantity < 1 || line.Quantity > domain.MaxQuantity ||
			line.Kept < 0 || line.Kept > line.Quantity || len(line.Targets) > seatCount {
			return domain.ExpenseDraft{}, invalid
		}
		remaining -= line.Amount
		var targets strings.Builder
		previous := 0
		for _, id := range line.Targets {
			if id <= previous {
				return domain.ExpenseDraft{}, invalid
			}
			if previous != 0 {
				targets.WriteByte(',')
			}
			targets.WriteString(strconv.Itoa(id))
			previous = id
		}
		item := domain.Item{Name: strings.TrimSpace(line.Name), Amount: line.Amount, Quantity: line.Quantity}
		if line.Kept != 0 {
			portion, err := item.Portion(line.Kept)
			if err != nil {
				return domain.ExpenseDraft{}, invalid
			}
			draft.Amount += portion.Amount
		}
		draft.Lines = append(draft.Lines, domain.ReceiptLine{Item: item, Kept: line.Kept, For: targets.String()})
	}
	if draft.Amount == 0 {
		return domain.ExpenseDraft{}, invalid
	}
	return draft, nil
}
