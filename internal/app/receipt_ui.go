package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

const receiptPageSize = 5

const (
	toggleReceiptItem actionKind = 100 + iota
	pageReceipt
	restoreReceiptItems
)

type receiptLabels struct {
	summary, total, included, hint, empty, save, restore string
}

var receiptEN = receiptLabels{
	summary:  "Page %d of %d · Kept %d/%d",
	total:    "Receipt total: %s %s",
	included: "Included amount: %s",
	hint:     "Tap to toggle or text new exclusions (2, 3); 0 keeps all.",
	empty:    "Include at least one item.",
	save:     "Save %s %s",
	restore:  "Restore all",
}

var receiptRU = receiptLabels{
	summary:  "Страница %d из %d · Учтено %d/%d",
	total:    "Сумма чека: %s %s",
	included: "Сумма к учёту: %s",
	hint:     "Нажмите на позицию или пришлите список исключений (2, 3); 0 — учесть всё.",
	empty:    "Оставьте хотя бы одну позицию.",
	save:     "Сохранить %s %s",
	restore:  "Вернуть всё",
}

func (r request) receiptLabels() *receiptLabels {
	if r.m == &ru {
		return &receiptRU
	}
	return &receiptEN
}

func (r request) receiptAction(d *dialogue, a action) error {
	if d.step != receiptStep || d.receipt == nil {
		return r.stale()
	}
	x := *d.receipt
	switch a.kind {
	case toggleReceiptItem:
		i := a.member
		if i < 0 || i >= len(x.items) || i/receiptPageSize != x.page {
			return r.stale()
		}
		x.excluded = slices.Clone(x.excluded)
		x.excluded[i] = !x.excluded[i]
	case pageReceipt:
		if a.member < 0 || a.member > (len(x.items)-1)/receiptPageSize {
			return r.stale()
		}
		x.page = a.member
	case restoreReceiptItems:
		x.excluded = make([]bool, len(x.items))
	default:
		return r.stale()
	}
	return r.previewReceipt(d.eventID, d.currency, &x)
}

func (r request) previewReceipt(id, code string, x *receipt) error {
	if ok, err := r.checkReceiptEvent(id, code); !ok {
		return err
	}
	labels := r.receiptLabels()
	count := len(x.items)
	lastPage := (count - 1) / receiptPageSize
	var total, included int64
	kept := 0
	for i, item := range x.items {
		total += item.Amount
		if !x.excluded[i] {
			included += item.Amount
			kept++
		}
	}

	// Each rendered keyboard owns its own actions, including the confirmation.
	d := &dialogue{step: receiptStep, eventID: id, currency: code, receipt: x}
	var rows [][]telegram.Button
	includedText := domain.FormatMoney(included, code)

	var text strings.Builder
	fmt.Fprintf(&text, labels.summary+"\n\n", x.page+1, lastPage+1, kept, count)
	start := x.page * receiptPageSize
	for i := start; i < min(count, start+receiptPageSize); i++ {
		item := x.items[i]
		name := line(item.Name)
		mark, tag := "🟢", ""
		if x.excluded[i] {
			mark, tag = "⚪", r.m.excludedTag
		}
		fmt.Fprintf(&text, "%d. %s — %s%s\n", i+1, name, domain.FormatMoney(item.Amount, code), tag)
		rows = append(rows, d.button(receiptItemLabel(mark, i+1, name), toggleReceiptItem, i))
	}
	fmt.Fprintf(&text, "\n"+labels.total, domain.FormatMoney(total, code), code)
	if kept < count {
		fmt.Fprintf(&text, "\n"+labels.included, includedText)
	}
	text.WriteString("\n\n" + labels.hint)
	if kept == 0 {
		text.WriteString("\n" + labels.empty)
	}

	var nav []telegram.Button
	if x.page > 0 {
		nav = append(nav, d.button("← "+r.m.prev, pageReceipt, x.page-1)...)
	}
	if x.page < lastPage {
		nav = append(nav, d.button(r.m.next+" →", pageReceipt, x.page+1)...)
	}
	if len(nav) != 0 {
		rows = append(rows, nav)
	}
	if kept > 0 {
		rows = append(rows, d.button(fmt.Sprintf(labels.save, includedText, code), saveReceipt, 0))
	}
	controls := d.button(r.m.cancel, cancelReceipt, 0)
	if kept < count {
		controls = append(d.button(labels.restore, restoreReceiptItems, 0), controls...)
	}
	return r.show(d, text.String(), append(rows, controls)...)
}

func receiptItemLabel(mark string, number int, name string) string {
	const nameLimit = 28
	if runes := []rune(name); len(runes) > nameLimit {
		name = strings.TrimSpace(string(runes[:nameLimit-1])) + "…"
	}
	return fmt.Sprintf("%s %d. %s", mark, number, name)
}
