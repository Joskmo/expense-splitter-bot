package chat

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type expenseLabels struct {
	amountPrompt, commentPrompt, editAmount, saved string
	historyPage                                    string
	personalTransfers, noPersonal, otherTransfers  string
}

var expenseEN = expenseLabels{
	amountPrompt:      "Send the amount in %s. To save it in one message, add a comment: %s food.",
	commentPrompt:     "Amount: %s\nSend a comment (1–160 characters) to save this expense.",
	editAmount:        "Edit amount",
	saved:             "Saved: %s — %s %s · your share: %s",
	historyPage:       "Page %d of %d",
	personalTransfers: "Your transfers",
	noPersonal:        "No transfers for you.",
	otherTransfers:    "Other transfers",
}

var expenseRU = expenseLabels{
	amountPrompt:      "Отправьте сумму в %s. Чтобы сохранить расход одним сообщением, добавьте комментарий: %s еда.",
	commentPrompt:     "Сумма: %s\nЧтобы сохранить расход, отправьте комментарий (1–160 символов).",
	editAmount:        "Изменить сумму",
	saved:             "Сохранено: %s — %s %s · ваша доля: %s",
	historyPage:       "Страница %d из %d",
	personalTransfers: "Ваши переводы",
	noPersonal:        "У вас нет переводов.",
	otherTransfers:    "Остальные переводы",
}

func (r request) expenseLabels() *expenseLabels {
	if r.m == &i18n.RU {
		return &expenseRU
	}
	return &expenseEN
}

func (r request) spendPrompt(code string) string {
	return fmt.Sprintf(r.expenseLabels().amountPrompt, code, domain.FormatMoney(1234, code))
}

func (r request) askExpenseComment(d *dialogue) error {
	labels := r.expenseLabels()
	return r.show(d, fmt.Sprintf(labels.commentPrompt, money(d.amount, d.currency)),
		eventButton(labels.editAmount, "spend", d.eventID), r.backButton(d.eventID))
}

func (r request) expenseSaved(x domain.Expense, code string) string {
	return fmt.Sprintf(r.expenseLabels().saved, line(x.Comment),
		domain.FormatMoney(x.Amount, code), code, domain.FormatMoney(x.Shares[x.Payer], code))
}

func (r request) historyPage(e *domain.Event, page int) error {
	return r.historyList(e, page, false, "")
}

func (r request) historyList(e *domain.Event, page int, receiptsOnly bool, notice string) error {
	const historyPageSize = 5
	owner := r.canAccess(e, true)
	if receiptsOnly && !owner {
		return r.denied()
	}
	indices := make([]int, 0, len(e.Expenses))
	for i := range e.Expenses {
		if !receiptsOnly || e.Expenses[i].IsReceipt() {
			indices = append(indices, i)
		}
	}
	count := len(indices)
	lastPage := max(0, count-1) / historyPageSize
	if notice != "" {
		page = min(max(0, page), lastPage)
	}
	if page < 0 || page > lastPage {
		return r.stale()
	}

	var text strings.Builder
	code := e.CurrencyCode()
	labels := r.historyLabels()
	title := r.m.History
	if receiptsOnly {
		title = labels.allReceipts
	}
	fmt.Fprintf(&text, "%s (%s)\n", title, code)
	if notice != "" {
		fmt.Fprintf(&text, "\n%s\n\n", notice)
	}
	if lastPage > 0 {
		fmt.Fprintf(&text, r.expenseLabels().historyPage, page+1, lastPage+1)
		text.WriteString("\n\n")
	}
	var d *dialogue
	var rows [][]telegram.Button
	if count == 0 {
		if receiptsOnly {
			text.WriteString(labels.noReceipts)
		} else {
			text.WriteString(r.m.NoExpenses)
			rows = append(rows, eventButton(r.m.Spend, "spend", e.ID))
		}
	} else {
		d = &dialogue{eventID: e.ID, currency: code, revision: &revision{from: page, receiptsOnly: receiptsOnly}}
		numbers := e.ExpenseNumbers()
		end := count - page*historyPageSize
		start := max(0, end-historyPageSize)
		for pos := end - 1; pos >= start; pos-- {
			i := indices[pos]
			x, number := e.Expenses[i], numbers[i]
			status := ""
			if x.Deleted {
				status = " · " + labels.deleted
			}
			fmt.Fprintf(&text, "#%d%s — %s — %s: %s\n", number, status, memberName(e, x.Payer), money(x.Amount, code), line(x.Comment))
			label := fmt.Sprintf("#%d · %s%s", number, domain.FormatMoney(x.Amount, code), status)
			rows = append(rows, d.button(label, revOpen, number))
		}
	}

	var nav []telegram.Button
	if page > 0 {
		nav = append(nav, telegram.Button{Text: r.m.Prev, Data: historyListCallback(e.ID, page-1, receiptsOnly)})
	}
	if page < lastPage {
		nav = append(nav, telegram.Button{Text: r.m.Next, Data: historyListCallback(e.ID, page+1, receiptsOnly)})
	}
	if len(nav) != 0 {
		rows = append(rows, nav)
	}
	if receiptsOnly {
		rows = append(rows, eventButton(labels.allExpenses, "history", e.ID))
	} else if owner {
		rows = append(rows, eventButton(labels.allReceipts, "receipts", e.ID))
	}
	return r.show(d, text.String(), append(rows, r.backButton(e.ID))...)
}

func (r request) balance(e *domain.Event) error {
	code := e.CurrencyCode()
	header := fmt.Sprintf("%s (%s)\n", r.m.Balance, code)
	transfers := e.Transfers()
	if len(transfers) == 0 {
		return r.show(nil, header+r.m.NoTransfers, r.backButton(e.ID))
	}

	var text strings.Builder
	text.WriteString(header)
	viewer, _ := e.MemberFor(r.u.UserID)
	labels := r.expenseLabels()
	text.WriteString("\n" + labels.personalTransfers + "\n")
	personal := 0
	for _, transfer := range transfers {
		if transfer.From == viewer.ID || transfer.To == viewer.ID {
			fmt.Fprintf(&text, r.m.Transfer, memberName(e, transfer.From), memberName(e, transfer.To), money(transfer.Amount, code))
			personal++
		}
	}
	if personal == 0 {
		text.WriteString(labels.noPersonal + "\n")
	}
	if personal < len(transfers) {
		text.WriteString("\n" + labels.otherTransfers + "\n")
		for _, transfer := range transfers {
			if transfer.From != viewer.ID && transfer.To != viewer.ID {
				fmt.Fprintf(&text, r.m.Transfer, memberName(e, transfer.From), memberName(e, transfer.To), money(transfer.Amount, code))
			}
		}
	}
	return r.showBalance(e.ID, text.String())
}

func (r request) showBalance(id, text string) error {
	// Use a conservative byte budget, breaking only between complete transfer lines.
	const limit = 4000
	if len(text) <= limit {
		return r.show(nil, text, r.backButton(id))
	}
	cut := balanceMessageEnd(text, limit)
	if err := r.show(nil, text[:cut]); err != nil {
		return err
	}
	text = text[cut:]
	for len(text) > limit {
		cut = balanceMessageEnd(text, limit)
		if err := r.sayNew(text[:cut]); err != nil {
			return err
		}
		text = text[cut:]
	}
	return r.sayNew(text, r.backButton(id))
}

func balanceMessageEnd(text string, limit int) int {
	if end := strings.LastIndexByte(text[:limit], '\n'); end >= 0 {
		return end + 1
	}
	// Legacy data may contain an overlong line. Don't split a UTF-8 rune.
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return limit
}
