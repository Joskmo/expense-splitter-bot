package domain

import (
	"errors"
	"strings"
)

func fullReceiptLines(items []Item) []ReceiptLine {
	if len(items) == 0 {
		return nil
	}
	lines := make([]ReceiptLine, len(items))
	for i, item := range items {
		lines[i] = ReceiptLine{Item: item, Kept: item.Units()}
	}
	return lines
}

// validate checks inputs to a new save or edit, including excluded rows.
func (d ExpenseDraft) validate() error {
	if strings.TrimSpace(d.Comment) == "" || !validText(d.Comment, 160) {
		return errors.New("comment must have 1–160 characters")
	}
	if len(d.Lines) > 80 {
		return errors.New("receipt must have at most 80 rows")
	}
	remaining := maxAmount
	for _, line := range d.Lines {
		item := line.Item
		if strings.TrimSpace(item.Name) == "" || !validText(item.Name, 80) ||
			item.Amount < 1 || item.Amount > remaining || !item.validQuantity() {
			return errors.New("invalid receipt row or full receipt total")
		}
		remaining -= item.Amount
	}
	return nil
}

// includedItems computes portions from full rows, including when restoring an
// older saved draft that predates the current receipt text and row limits.
func (d ExpenseDraft) includedItems() ([]Item, error) {
	if d.Amount < 1 || d.Amount > maxAmount {
		return nil, errInvalidAmount
	}
	if len(d.Lines) == 0 {
		return nil, nil
	}
	items := make([]Item, 0, len(d.Lines))
	remaining := d.Amount
	for _, line := range d.Lines {
		if line.Kept == 0 {
			continue
		}
		item, err := line.Item.Portion(line.Kept)
		if err != nil {
			return nil, err
		}
		if item.Amount > remaining {
			return nil, errors.New("included items must sum to the expense amount")
		}
		remaining -= item.Amount
		items = append(items, item)
	}
	if remaining != 0 {
		return nil, errors.New("included items must sum to the expense amount")
	}
	return items, nil
}
