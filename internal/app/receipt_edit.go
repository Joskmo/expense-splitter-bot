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

const receiptEditAmountStep step = 80

func (r request) showReceiptEdit(id, code string, x *receipt, s step, i int, notice string) error {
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

	item := x.items[i]
	units := 0
	var included int64
	if !x.excluded[i] {
		units = x.kept[i]
		portion, err := item.Portion(units)
		if err != nil {
			return r.stale()
		}
		included = portion.Amount
	}
	text := fmt.Sprintf("%d. %s\n%s: %d\n%s: %s", i+1, line(item.Name), labels.quantity, item.Units(), labels.amount, money(item.Amount, code))
	text += "\n" + fmt.Sprintf(labels.included, fmt.Sprintf("%s (%d/%d)", money(included, code), units, item.Units()))
	switch s {
	case receiptEditItemStep:
		fields := append(d.button(labels.name, editReceiptName, i), d.button(labels.quantity, editReceiptQuantity, i)...)
		fields = append(fields, d.button(labels.amount, editReceiptAmount, i)...)
		return r.show(d, text, fields, d.button(labels.back, editReceipt, 0))
	case receiptEditNameStep:
		text += "\n\n" + labels.askName
	case receiptEditQuantityStep:
		text += "\n\n" + labels.askQuantity
	case receiptEditAmountStep:
		text += "\n\n" + fmt.Sprintf(labels.askAmount, code)
	}
	if notice != "" {
		text += "\n" + notice
	}
	return r.show(d, text, d.button(labels.back, chooseReceiptItem, i))
}

func (r request) editReceiptText(d *dialogue, raw string) error {
	if e, err := r.checkReceiptDraft(d); e == nil {
		return err
	}
	x := *d.receipt
	i := d.receiptIndex
	item := x.items[i]
	text := strings.TrimSpace(raw)
	retry := func(notice string) error {
		return r.showReceiptEdit(d.eventID, d.currency, d.receipt, d.step, i, notice)
	}
	switch d.step {
	case receiptEditNameStep:
		if !validReceiptName(raw, text) {
			return retry("")
		}
		item.Name = text
	case receiptEditQuantityStep:
		units, ok := pageNumber(text)
		if !ok || units < 1 || units > domain.MaxQuantity {
			return retry("")
		}
		if units != item.Units() {
			x.kept = slices.Clone(x.kept)
			x.kept[i] = units
			x.excluded = slices.Clone(x.excluded)
			x.excluded[i] = false
			item.Quantity = units
		}
	case receiptEditAmountStep:
		amount, err := parseSpendAmount(text, d.currency)
		if err != nil {
			return retry(r.receiptLabels().badAmount)
		}
		item.Amount = amount
		if _, err := item.Portion(x.kept[i]); err != nil {
			if !x.excluded[i] {
				return retry(r.receiptLabels().badPortion)
			}
			// The row stays excluded; toggling it back on must keep a valid count.
			x.kept = slices.Clone(x.kept)
			x.kept[i] = item.Units()
		}
	default:
		return r.stale()
	}
	x.items = slices.Clone(x.items)
	x.items[i] = item
	if d.step == receiptEditAmountStep && !validItems(x.items) {
		return retry(r.receiptLabels().badAmount)
	}
	return r.previewReceipt(d.eventID, d.currency, &x)
}

func validReceiptName(raw, trimmed string) bool {
	return trimmed != "" && utf8.ValidString(trimmed) && utf8.RuneCountInString(trimmed) <= 80 &&
		!strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' })
}
