package chat

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const receiptPageSize = 5

const (
	toggleReceiptItem actionKind = 100 + iota
	pageReceipt
	restoreReceiptItems
	decreaseReceiptUnits
	increaseReceiptUnits
	editReceipt
	chooseReceiptItem
	editReceiptName
	editReceiptQuantity
	returnToReceipt
	editReceiptAmount
)

type receiptLabels struct {
	summary, total, included, hint, unitHint, empty, save, restore string
	edit, chooseItem, name, quantity, askName, askQuantity, back   string
	amount, askAmount, badAmount, badPortion                       string
	draftHeader, draftUnitHint                                     string
}

var receiptEN = receiptLabels{
	summary:       "Page %d of %d · Kept %d/%d lines",
	total:         "Receipt total: %s %s",
	included:      "Included amount: %s",
	hint:          "Tap to toggle or text new exclusions (2, 3); 0 keeps all.",
	unitHint:      "−/+ one unit · Tap number for whole row · Exclude: 2, 3 · Restore: 0",
	draftHeader:   "Editing an existing receipt. Send item numbers (2, 3) to add exclusions, tap a row to toggle it, or send 0 to restore all.",
	draftUnitHint: "−/+ one unit · Tap number for whole row",
	empty:         "Include at least one item.",
	save:          "Save %s %s",
	restore:       "Restore all",
	edit:          "Edit",
	chooseItem:    "Choose an item to edit.",
	name:          "Name",
	quantity:      "Quantity",
	amount:        "Line total",
	askName:       "Enter the item name on one line (up to 80 characters).",
	askQuantity:   "How many units were purchased? Send a whole number, for example 6. All units are included again only if you change the quantity. The line total stays the same.",
	askAmount:     "Enter the full discounted line total in %s, not the unit price.",
	badAmount:     "Enter a valid positive amount. The line and receipt totals must be within the amount limit.",
	badPortion:    "The selected units would round to zero. Enter a larger total or go back and include more units.",
	back:          "Back",
}

var receiptRU = receiptLabels{
	summary:       "Страница %d из %d · Учтено %d/%d строк",
	total:         "Сумма чека: %s %s",
	included:      "Сумма к учёту: %s",
	hint:          "Нажмите на позицию или пришлите список исключений (2, 3); 0 — учесть всё.",
	unitHint:      "−/+ по одной штуке · Номер — вся строка · 2, 3 — исключить · 0 — вернуть всё",
	draftHeader:   "Редактирование сохранённого чека. Отправьте номера (2, 3), чтобы добавить позиции к исключениям. Нажмите на позицию, чтобы включить или исключить её, или отправьте 0, чтобы вернуть всё.",
	draftUnitHint: "−/+ по одной штуке · Номер — вся строка",
	empty:         "Оставьте хотя бы одну позицию.",
	save:          "Сохранить %s %s",
	restore:       "Вернуть всё",
	edit:          "Исправить",
	chooseItem:    "Выберите позицию для исправления.",
	name:          "Название",
	quantity:      "Количество",
	amount:        "Сумма строки",
	askName:       "Введите название товара в одну строку (до 80 символов).",
	askQuantity:   "Сколько штук купили по чеку? Отправьте целое число, например 6. Все штуки снова войдут в расчёт, только если изменить количество. Сумма строки не изменится.",
	askAmount:     "Введите полную сумму строки со скидкой в %s, а не цену за штуку.",
	badAmount:     "Введите корректную положительную сумму. Суммы строки и чека не должны превышать лимит.",
	badPortion:    "Сумма выбранного количества округляется до нуля. Введите большую сумму или вернитесь и учтите больше штук.",
	back:          "Назад",
}

func (r request) receiptLabels() *receiptLabels {
	if r.m == &i18n.RU {
		return &receiptRU
	}
	return &receiptEN
}

func (r request) receiptAction(d *dialogue, a action) error {
	e, err := r.checkReceiptDraft(d)
	if e == nil {
		return err
	}
	x := *d.receipt
	i := a.member
	switch a.kind {
	case toggleReceiptItem, decreaseReceiptUnits, increaseReceiptUnits:
		if i < 0 || i >= len(x.items) || i/receiptPageSize != x.page {
			return r.stale()
		}
		switch a.kind {
		case toggleReceiptItem:
			x.excluded = slices.Clone(x.excluded)
			x.excluded[i] = !x.excluded[i]
		case decreaseReceiptUnits:
			x.adjustUnits(i, -1)
		case increaseReceiptUnits:
			x.adjustUnits(i, 1)
		}
	case pageReceipt:
		if i < 0 || i > x.lastPage() {
			return r.stale()
		}
		x.page = i
		if d.step == receiptEditListStep {
			return r.showReceiptEdit(d.eventID, d.currency, &x, receiptEditListStep, 0, "")
		}
	case restoreReceiptItems:
		x.restoreAll()
	case cancelReceipt:
		r.clear()
		if v := x.revision; v != nil {
			return r.expenseDetail(e, v.location(), 0, "")
		}
		return r.eventAction("open", d.eventID)
	case editReceipt:
		return r.showReceiptEdit(d.eventID, d.currency, &x, receiptEditListStep, 0, "")
	case chooseReceiptItem, editReceiptName, editReceiptQuantity, editReceiptAmount:
		if i < 0 || i >= len(x.items) || i/receiptPageSize != x.page {
			return r.stale()
		}
		s := receiptEditItemStep
		switch a.kind {
		case editReceiptName:
			s = receiptEditNameStep
		case editReceiptQuantity:
			s = receiptEditQuantityStep
		case editReceiptAmount:
			s = receiptEditAmountStep
		}
		return r.showReceiptEdit(d.eventID, d.currency, &x, s, i, "")
	case returnToReceipt:
	default:
		return r.stale()
	}
	return r.previewReceipt(d.eventID, d.currency, &x)
}

func (r request) previewReceipt(id, code string, x *receipt) error {
	portions, included, err := x.portions()
	if err != nil {
		return r.stale()
	}
	labels := r.receiptLabels()
	count := len(x.items)
	var total int64
	kept := 0
	changed := false
	for i, item := range x.items {
		total += item.Amount
		if portions[i].Amount > 0 {
			kept++
		}
		changed = changed || x.excluded[i] || x.kept[i] != item.Units()
	}

	// Each rendered keyboard owns its own actions, including the confirmation.
	d := &dialogue{step: receiptStep, eventID: id, currency: code, receipt: x}
	var rows [][]telegram.Button
	includedText := domain.FormatMoney(included, code)

	var text strings.Builder
	hint, unitHint := labels.hint, labels.unitHint
	if x.revision != nil {
		text.WriteString(labels.draftHeader + "\n\n")
		if slices.ContainsFunc(x.revision.draft.Lines, func(row domain.ReceiptLine) bool { return row.For != "" }) {
			text.WriteString(r.revisionText(
				"Some items are split among specific participants. Edits keep those assignments.",
				"Некоторые позиции делятся только между указанными участниками. При редактировании эти назначения сохраняются.") + "\n\n")
		}
		hint, unitHint = "", labels.draftUnitHint
	}
	fmt.Fprintf(&text, labels.summary+"\n\n", x.page+1, x.lastPage()+1, kept, count)
	start := x.page * receiptPageSize
	for i := start; i < min(count, start+receiptPageSize); i++ {
		item := x.items[i]
		name := line(item.Name)
		mark, tag := "🟢", ""
		if x.excluded[i] {
			mark, tag = "⚪", r.m.ExcludedTag
		}
		totalUnits := item.Units()
		if totalUnits == 1 {
			fmt.Fprintf(&text, "%d. %s — %s%s\n", i+1, name, domain.FormatMoney(item.Amount, code), tag)
			rows = append(rows, d.button(receiptItemLabel(mark+" ", i+1, name), toggleReceiptItem, i))
			continue
		}

		hint = unitHint
		units := x.kept[i]
		if x.excluded[i] {
			units = 0
		}
		counts := fmt.Sprintf("%d/%d", units, totalUnits)
		fmt.Fprintf(&text, "%d. %s — %s · %s%s\n", i+1, name, counts, domain.FormatMoney(portions[i].Amount, code), tag)
		var row []telegram.Button
		if units > 0 {
			row = d.button("−", decreaseReceiptUnits, i)
		}
		row = append(row, d.button(fmt.Sprintf("%s %d. %s", mark, i+1, counts), toggleReceiptItem, i)...)
		if units < totalUnits {
			row = append(row, d.button("+", increaseReceiptUnits, i)...)
		}
		rows = append(rows, row)
	}
	fmt.Fprintf(&text, "\n"+labels.total, domain.FormatMoney(total, code), code)
	if changed {
		fmt.Fprintf(&text, "\n"+labels.included, includedText)
	}
	if hint != "" {
		text.WriteString("\n\n" + hint)
	}
	if kept == 0 {
		text.WriteString("\n" + labels.empty)
	}

	if nav := r.receiptNavigation(d); len(nav) != 0 {
		rows = append(rows, nav)
	}
	if kept > 0 {
		save := d.button(fmt.Sprintf(labels.save, includedText, code), saveReceipt, 0)
		save[0].Style = "success"
		rows = append(rows, save)
	}
	if x.revision == nil && d.nonce != "" {
		if mini := r.miniButton(url.Values{"event": {id}, "draft": {d.nonce}}); len(mini) != 0 {
			rows = append(rows, mini)
		}
	}
	controls := append(d.button(r.m.Cancel, cancelReceipt, 0), d.button(labels.edit, editReceipt, 0)...)
	if changed {
		controls = append(d.button(labels.restore, restoreReceiptItems, 0), controls...)
	}
	return r.show(d, text.String(), append(rows, controls)...)
}

func (x *receipt) lastPage() int { return (len(x.items) - 1) / receiptPageSize }

func (r request) receiptNavigation(d *dialogue) []telegram.Button {
	page := d.receipt.page
	var nav []telegram.Button
	if page > 0 {
		nav = d.button("← "+r.m.Prev, pageReceipt, page-1)
	}
	if page < d.receipt.lastPage() {
		nav = append(nav, d.button(r.m.Next+" →", pageReceipt, page+1)...)
	}
	return nav
}

func receiptItemLabel(prefix string, number int, name string) string {
	const nameLimit = 28
	if runes := []rune(name); len(runes) > nameLimit {
		name = strings.TrimSpace(string(runes[:nameLimit-1])) + "…"
	}
	return fmt.Sprintf("%s%d. %s", prefix, number, name)
}
