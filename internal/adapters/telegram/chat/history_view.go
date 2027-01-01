package chat

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const historyDetailPageSize = 5

type historyLabels struct {
	expense, payer, recorded, share, oldShare, items     string
	itemFor                                              string
	edit, remove, restore, changes, details              string
	prev, next, back                                     string
	deleted, deletedNote, noChanges, revertButton        string
	changed, edited, restored, reverted, commentEdit     string
	legacySplit, legacyReceipt, unknownMember            string
	allReceipts, allExpenses, backToReceipts, noReceipts string
}

var historyEN = historyLabels{
	expense: "Expense", payer: "Paid by", recorded: "Recorded", share: "Your share",
	oldShare: "Your share before deletion", items: "Included items", itemFor: "For",
	edit: "Edit", remove: "Delete", restore: "Restore", changes: "Changes", details: "Expense details",
	prev: "← Previous", next: "Next →", back: "Back to history",
	deleted: "Deleted", deletedNote: "Deleted — not counted in balances.", noChanges: "No changes yet.",
	revertButton: "Revert to before change #%d",
	changed:      "Changed", edited: "Edited", restored: "Restored", reverted: "Reverted", commentEdit: "comment changed",
	legacySplit:   "Older expense: edits use the recorded shares because no split was saved.",
	legacyReceipt: "Original receipt rows or quantities may be missing. Only saved portions can be edited.",
	unknownMember: "Unknown participant",
	allReceipts:   "All receipts", allExpenses: "All expenses", backToReceipts: "Back to receipts", noReceipts: "No receipts yet.",
}

var historyRU = historyLabels{
	expense: "Расход", payer: "Оплатил(а)", recorded: "Дата записи", share: "Ваша доля",
	oldShare: "Ваша доля до удаления", items: "Включённые позиции", itemFor: "Для",
	edit: "Изменить", remove: "Удалить", restore: "Восстановить", changes: "Изменения", details: "Детали расхода",
	prev: "← Предыдущая", next: "Следующая →", back: "К истории",
	deleted: "Удалено", deletedNote: "Расход удалён и не учитывается в балансе.", noChanges: "Изменений пока нет.",
	revertButton: "Откатить до изменения #%d",
	changed:      "Изменено", edited: "Отредактировано", restored: "Восстановлено", reverted: "Отменено изменение", commentEdit: "изменён комментарий",
	legacySplit:   "Старый расход: при изменении используются прежние доли, так как схема деления не сохранена.",
	legacyReceipt: "Исходные позиции или количества могли не сохраниться. Изменить можно только сохранённые части.",
	unknownMember: "Неизвестный участник",
	allReceipts:   "Все чеки", allExpenses: "Все расходы", backToReceipts: "К чекам", noReceipts: "Чеков пока нет.",
}

func (r request) historyLabels() *historyLabels {
	if r.m == &i18n.RU {
		return &historyRU
	}
	return &historyEN
}

func (r request) expenseDetail(e *domain.Event, v revision, page int, notice string) error {
	viewer, active := e.MemberFor(r.u.UserID)
	if !active {
		return r.denied()
	}
	x, number := historyFind(e, v.key)
	if x == nil {
		return r.stale()
	}
	// Items stores only the portions that contributed to this expense.
	lastPage := max(0, len(x.Items)-1) / historyDetailPageSize
	if page < 0 || page > lastPage {
		return r.stale()
	}

	labels := r.historyLabels()
	d := historyDialogue(e, v)
	code := d.currency
	author := r.actor().IsPayer(e, x)
	var text strings.Builder
	fmt.Fprintf(&text, "%s #%d · %s\n", labels.expense, number, historyMoney(x.Amount, code))
	share := labels.share
	if x.Deleted {
		fmt.Fprintln(&text, labels.deletedNote)
		share = labels.oldShare
	}
	fmt.Fprintf(&text, "%s: %s\n%s: %s\n", labels.payer, historyMemberName(e, x.Payer, labels),
		share, historyMoney(x.Shares[viewer.ID], code))
	if !x.CreatedAt.IsZero() {
		fmt.Fprintf(&text, "%s: %s\n", labels.recorded, historyTime(x.CreatedAt))
	}
	fmt.Fprintf(&text, "\n%s\n", line(x.Comment))

	if len(x.Items) > 0 {
		fmt.Fprintf(&text, "\n%s", labels.items)
		if lastPage > 0 {
			fmt.Fprintf(&text, " · "+r.expenseLabels().historyPage, page+1, lastPage+1)
		}
		text.WriteByte('\n')
		historyReceiptItems(&text, e, x, labels, code, page*historyDetailPageSize)
	}
	if x.LegacySplit() {
		fmt.Fprintf(&text, "\n%s\n", labels.legacySplit)
	}
	if author && len(x.Items) > 0 && (len(x.Lines) == 0 || (x.LegacySplit() && x.CreatedAt.IsZero())) {
		fmt.Fprintf(&text, "\n%s\n", labels.legacyReceipt)
	}
	if notice != "" {
		fmt.Fprintf(&text, "\n%s\n", notice)
	}

	rows := r.historyPager(nil, d, revDetail, page, lastPage)
	if author {
		if x.Deleted {
			rows = append(rows, d.button(labels.restore, revRestore, 0))
		} else {
			rows = append(rows, append(d.button(labels.edit, revEdit, page), d.button(labels.remove, revDelete, 0)...))
			if x.IsReceipt() {
				if mini := r.miniButton(url.Values{"event": {e.ID}, "expense": {strconv.Itoa(number)}}); len(mini) != 0 {
					rows = append(rows, mini)
					r.card = miniCard{eventID: e.ID, expense: number, detail: d}
				}
			}
		}
	}
	if r.canPurgeReceipt(e, x) {
		rows = append(rows, r.purgeButton(d))
	}
	return r.show(d, strings.TrimSpace(text.String()), append(rows, d.button(labels.changes, revChanges, 0), r.historyBack(e.ID, v))...)
}

func historyReceiptItems(text *strings.Builder, e *domain.Event, x *domain.Expense, labels *historyLabels, code string, from int) {
	// Each portion in Items corresponds to the next kept row, even across pages.
	// Use the full rows only for targets; all item data comes from the kept portions.
	full := 0
	for i, item := range x.Items[:min(from+historyDetailPageSize, len(x.Items))] {
		var targets string
		for full < len(x.Lines) {
			row := x.Lines[full]
			full++
			if row.Kept > 0 {
				targets = row.For
				break
			}
		}
		if i < from {
			continue
		}
		fmt.Fprintf(text, "• %s ×%d — %s", line(item.Name), item.Units(), historyMoney(item.Amount, code))
		if targets != "" {
			const targetLimit = 3
			var names []string
			for token := range strings.SplitSeq(targets, ",") {
				if len(names) == targetLimit {
					names = append(names, "…")
					break
				}
				id, _ := strconv.Atoi(token)
				names = append(names, revisionPreviewText(historyMemberName(e, id, labels), 32))
			}
			fmt.Fprintf(text, " · %s: %s", labels.itemFor, strings.Join(names, ", "))
		}
		text.WriteByte('\n')
	}
}

func (r request) expenseChanges(e *domain.Event, v revision, page int) error {
	_, active := e.MemberFor(r.u.UserID)
	if !active {
		return r.denied()
	}
	x, number := historyFind(e, v.key)
	if x == nil {
		return r.stale()
	}
	count := len(x.Changes)
	lastPage := max(0, count-1) / historyDetailPageSize
	if page < 0 || page > lastPage {
		return r.stale()
	}

	labels := r.historyLabels()
	d := historyDialogue(e, v)
	var text strings.Builder
	fmt.Fprintf(&text, "%s · %s #%d\n", labels.changes, labels.expense, number)
	if x.Deleted {
		fmt.Fprintln(&text, labels.deletedNote)
	}
	if lastPage > 0 {
		fmt.Fprintf(&text, r.expenseLabels().historyPage+"\n", page+1, lastPage+1)
	}
	if count == 0 {
		fmt.Fprintln(&text, labels.noChanges)
	}

	canRevert := r.actor().IsPayer(e, x) && !x.Deleted
	var current domain.ExpenseDraft
	if canRevert && count > 0 {
		current = x.Draft()
	}
	var rows [][]telegram.Button
	end := count - page*historyDetailPageSize
	for i := end - 1; i >= max(0, end-historyDetailPageSize); i-- {
		change := x.Changes[i]
		kind := labels.changed
		before := historyMoney(change.Before.Amount, d.currency)
		switch change.Kind {
		case "edit":
			kind = labels.edited
			afterComment := x.Comment
			if i+1 < count {
				afterComment = x.Changes[i+1].Before.Comment
			}
			if change.Before.Comment != afterComment {
				kind += " · " + labels.commentEdit
			}
		case "delete":
			kind = labels.deleted
		case "restore":
			kind = labels.restored
			before += " (" + labels.deleted + ")"
		case "revert":
			kind = labels.reverted
		}
		fmt.Fprintf(&text, "\n#%d · %s · %s\n%s: %s → %s\n", i+1, historyTime(change.At),
			historyMemberName(e, change.Actor, labels), kind, before, historyMoney(change.AfterAmount, d.currency))
		if canRevert && change.Kind != "restore" {
			before := change.Before
			if before.Amount != current.Amount || before.Comment != current.Comment || !slices.Equal(before.Lines, current.Lines) {
				rows = append(rows, d.button(fmt.Sprintf(labels.revertButton, i+1), revRevert, i))
			}
		}
	}
	rows = r.historyPager(rows, d, revChanges, page, lastPage)
	return r.show(d, strings.TrimSpace(text.String()), append(rows, d.button(labels.details, revDetail, 0), r.historyBack(e.ID, v))...)
}

func historyFind(e *domain.Event, key string) (*domain.Expense, int) {
	for i := range e.Expenses {
		if e.Expenses[i].Key == key {
			return &e.Expenses[i], e.ExpenseNumbers()[i]
		}
	}
	return nil, 0
}

func historyDialogue(e *domain.Event, v revision) *dialogue {
	return &dialogue{eventID: e.ID, currency: e.CurrencyCode(), revision: &revision{
		key: v.key, version: v.version, from: v.from, receiptsOnly: v.receiptsOnly,
	}}
}

func (r request) historyPager(rows [][]telegram.Button, d *dialogue, kind actionKind, page, lastPage int) [][]telegram.Button {
	labels := r.historyLabels()
	var nav []telegram.Button
	if page > 0 {
		nav = append(nav, d.button(labels.prev, kind, page-1)...)
	}
	if page < lastPage {
		nav = append(nav, d.button(labels.next, kind, page+1)...)
	}
	if len(nav) != 0 {
		rows = append(rows, nav)
	}
	return rows
}

func (r request) historyBack(id string, v revision) []telegram.Button {
	labels := r.historyLabels()
	label := labels.back
	if v.receiptsOnly {
		label = labels.backToReceipts
	}
	return button(label, historyListCallback(id, v.from, v.receiptsOnly))
}

func historyListCallback(id string, page int, receiptsOnly bool) string {
	verb := "history"
	if receiptsOnly {
		verb = "receipts"
	}
	return fmt.Sprintf("%s:%s:%d", verb, id, page)
}

func historyMemberName(e *domain.Event, id int, labels *historyLabels) string {
	if name := memberName(e, id); name != "" {
		return name
	}
	return labels.unknownMember
}

func historyMoney(amount int64, code string) string {
	return domain.FormatMoney(amount, code) + " " + code
}

func historyTime(at time.Time) string {
	return at.UTC().Format("2006-01-02 15:04 UTC")
}
