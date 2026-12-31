package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func (r request) showReceiptEdit(id, code string, x *receipt, s step, i int) error {
	d := &dialogue{step: s, eventID: id, currency: code, receipt: x, receiptIndex: i}
	labels := r.receiptLabels()
	var rows [][]telegram.Button
	if s == receiptEditListStep {
		var text strings.Builder
		text.WriteString(labels.chooseItem)
		start := x.page * receiptPageSize
		for j := start; j < min(len(x.items), start+receiptPageSize); j++ {
			name := line(x.items[j].Name)
			fmt.Fprintf(&text, "\n%d. %s", j+1, name)
			rows = append(rows, d.button(receiptItemLabel("", j+1, name), chooseReceiptItem, j))
		}
		if nav := r.receiptNavigation(d); len(nav) != 0 {
			rows = append(rows, nav)
		}
		return r.show(d, text.String(), append(rows, d.button(labels.back, returnToReceipt, 0))...)
	}

	text := fmt.Sprintf("%d. %s", i+1, line(x.items[i].Name))
	switch s {
	case receiptEditItemStep:
		fields := append(d.button(labels.name, editReceiptName, i), d.button(labels.quantity, editReceiptQuantity, i)...)
		return r.show(d, text, fields, d.button(labels.back, editReceipt, 0))
	case receiptEditNameStep:
		text += "\n\n" + labels.askName
	case receiptEditQuantityStep:
		text += "\n\n" + labels.askQuantity
	}
	return r.show(d, text, d.button(labels.back, chooseReceiptItem, i))
}

func (r request) editReceiptText(d *dialogue, raw string) error {
	if ok, err := r.checkReceiptEvent(d.eventID, d.currency); !ok {
		return err
	}
	x := *d.receipt
	i := d.receiptIndex
	item := x.items[i]
	text := strings.TrimSpace(raw)
	if d.step == receiptEditNameStep {
		if !validReceiptName(raw, text) {
			return r.showReceiptEdit(d.eventID, d.currency, &x, d.step, i)
		}
		item.Name = text
	} else {
		units, ok := pageNumber(text)
		if !ok || units < 1 || units > domain.MaxQuantity {
			return r.showReceiptEdit(d.eventID, d.currency, &x, d.step, i)
		}
		if units != item.Units() {
			x.kept = slices.Clone(x.kept)
			x.kept[i] = units
			x.excluded = slices.Clone(x.excluded)
			x.excluded[i] = false
		}
		item.Quantity = units
	}
	x.items = slices.Clone(x.items)
	x.items[i] = item
	return r.previewReceipt(d.eventID, d.currency, &x)
}

func validReceiptName(raw, trimmed string) bool {
	return trimmed != "" && utf8.ValidString(trimmed) && utf8.RuneCountInString(trimmed) <= 80 &&
		!strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' })
}
