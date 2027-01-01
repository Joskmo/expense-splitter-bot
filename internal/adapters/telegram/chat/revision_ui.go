package chat

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) revisionText(english, russian string) string {
	if r.m == &i18n.RU {
		return russian
	}
	return english
}

func (r request) revisionEditDraft(id, code string, v revision) error {
	if len(v.draft.Lines) != 0 {
		return r.startReceiptRevision(id, code, v)
	}
	return r.revisionManual(id, code, v, 0, "")
}

func (r request) revisionManual(id, code string, v revision, s step, notice string) error {
	d := &dialogue{step: s, eventID: id, currency: code, revision: &v}
	amountLabel := r.revisionText("Amount", "Сумма")
	commentLabel := r.revisionText("Comment", "Комментарий")
	summary := fmt.Sprintf("%s: %s\n%s: %s", amountLabel, money(v.draft.Amount, code), commentLabel, v.draft.Comment)
	if notice != "" {
		summary = notice + "\n\n" + summary
	}
	cancel := d.button(r.m.Cancel, revCancel, 0)
	switch s {
	case revisionAmountStep:
		prompt := r.revisionText("Send the new amount in %s, for example %s.", "Отправьте новую сумму в %s, например %s.")
		summary += "\n\n" + fmt.Sprintf(prompt, code, domain.FormatMoney(1234, code))
	case revisionCommentStep:
		summary += "\n\n" + r.revisionText("Send the new comment (1–160 characters).", "Отправьте новый комментарий (1–160 символов).")
	default:
		return r.show(d, r.revisionText("Edit expense", "Изменение расхода")+"\n\n"+summary,
			d.button(amountLabel, revAmount, 0), d.button(commentLabel, revComment, 0),
			d.button(r.revisionText("Save", "Сохранить"), revSave, 0), cancel)
	}
	return r.show(d, summary, d.button(r.revisionText("Back to draft", "К черновику"), revBackDraft, 0), cancel)
}

func (r request) revisionManualText(d *dialogue, text string) error {
	v := *d.revision
	e, x, err := r.revisionCurrent(d.eventID, d.currency, v)
	if e == nil {
		return err
	}
	if !r.revisionIsPayer(e, x) {
		return r.revisionDenied()
	}
	if x.Deleted {
		return r.revisionStale(e.ID, v.receiptsOnly)
	}
	var invalid string
	switch d.step {
	case revisionAmountStep:
		amount, err := parseSpendAmount(text, d.currency)
		if err != nil {
			invalid = r.revisionText("Enter a valid positive amount.", "Введите допустимую положительную сумму.")
		} else {
			v.draft.Amount = amount
		}
	case revisionCommentStep:
		if !validExpenseComment(text) {
			invalid = r.revisionText("The comment must not be blank or longer than 160 characters.", "Комментарий не должен быть пустым или длиннее 160 символов.")
		} else {
			v.draft.Comment = text
		}
	}
	if invalid != "" {
		return r.revisionManual(d.eventID, d.currency, v, d.step, invalid)
	}
	return r.revisionManual(d.eventID, d.currency, v, 0, "")
}

func (r request) reviewRevision(id, code string, v revision) error {
	e, x, err := r.revisionCurrent(id, code, v)
	if e == nil {
		return err
	}
	if !r.revisionIsPayer(e, x) {
		return r.revisionDenied()
	}
	return r.revisionReview(e, x, v)
}

func (r request) revisionReview(e *domain.Event, x *domain.Expense, v revision) error {
	if x.Deleted != (v.op == "restore") {
		return r.revisionStale(e.ID, v.receiptsOnly)
	}
	before := x.Draft()
	after := before
	var title, consequence string
	switch v.op {
	case "edit":
		after = v.draft
		title = r.revisionText("Save these changes?", "Сохранить изменения?")
	case "delete":
		after.Amount = 0
		title = r.revisionText("Delete this expense?", "Удалить этот расход?")
		consequence = r.revisionText("It will no longer count in totals or balances, but can be restored from history.",
			"Расход не будет учитываться в итогах и балансе. Его можно восстановить из истории.")
	case "restore":
		before.Amount = 0
		title = r.revisionText("Restore this expense?", "Восстановить этот расход?")
		consequence = r.revisionText("It will count in totals and balances again.", "Расход снова будет учитываться в итогах и балансе.")
	case "revert":
		if v.changeIndex < 0 || v.changeIndex >= len(x.Changes) || x.Changes[v.changeIndex].Kind == "restore" {
			return r.revisionStale(e.ID, v.receiptsOnly)
		}
		after = x.Changes[v.changeIndex].Before
		title = r.revisionText("Revert to this earlier version?", "Вернуться к этой предыдущей версии?")
	default:
		return r.revisionStale(e.ID, v.receiptsOnly)
	}
	if v.op == "edit" || v.op == "revert" {
		if before.Amount == after.Amount && before.Comment == after.Comment && slices.Equal(before.Lines, after.Lines) {
			if v.op == "edit" && len(after.Lines) == 0 {
				return r.revisionManual(e.ID, e.CurrencyCode(), v, 0, r.revisionNoChanges())
			}
			return r.expenseDetail(e, v.location(), 0, r.revisionNoChanges())
		}
	}
	if v.op == "edit" && len(after.Lines) > 0 && after.Amount <= 0 {
		return r.expenseDetail(e, v.location(), 0, r.m.EmptyReceipt)
	}

	code := e.CurrencyCode()
	v.draft.Lines = slices.Clone(v.draft.Lines)
	d := &dialogue{eventID: e.ID, currency: code, revision: &v}
	confirm := d.button(r.revisionText("Confirm", "Подтвердить"), revConfirm, 0)
	confirm[0].Style = "success"
	if v.op == "delete" {
		confirm[0].Style = "danger"
	}
	rows := [][]telegram.Button{confirm}
	if v.op == "edit" {
		rows = append(rows, d.button(r.revisionText("Back to draft", "К черновику"), revBackDraft, 0))
	}
	rows = append(rows, d.button(r.m.Cancel, revCancel, 0))
	_, number := historyFind(e, x.Key)
	return r.show(d, r.revisionSummary(title, consequence, code, number, before, after), rows...)
}

func (r request) revisionSummary(title, consequence, code string, number int, before, after domain.ExpenseDraft) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s\n\n%s #%d\n%s: %s → %s", title, r.historyLabels().expense, number,
		r.revisionText("Amount", "Сумма"), money(before.Amount, code), money(after.Amount, code))
	fmt.Fprintf(&text, "\n%s: “%s”", r.revisionText("Comment", "Комментарий"), revisionPreviewText(before.Comment, 160))
	if before.Comment != after.Comment {
		fmt.Fprintf(&text, " → “%s”", revisionPreviewText(after.Comment, 160))
	}
	text.WriteString("\n\n")
	if consequence != "" {
		fmt.Fprintln(&text, consequence)
	}
	text.WriteString(r.revisionText("Balance changes use the original group for this expense.",
		"Изменения баланса рассчитываются для исходной группы участников этого расхода."))
	r.revisionReceiptChanges(&text, code, before.Lines, after.Lines)
	return text.String()
}

func (r request) revisionReceiptChanges(text *strings.Builder, code string, before, after []domain.ReceiptLine) {
	// Four rows with at most two 80-rune names each, plus two 160-rune
	// comments, leave room for amounts and warnings even at two UTF-16 units per rune.
	const shownLimit = 4
	var details strings.Builder
	var changed, visible int
	for i := range max(len(before), len(after)) {
		var old, next *domain.ReceiptLine
		if i < len(before) {
			old = &before[i]
		}
		if i < len(after) {
			next = &after[i]
		}
		if old != nil && next != nil {
			if *old == *next {
				continue
			}
			if old.Kept == 0 && next.Kept > 0 {
				visible++
			}
		}
		changed++
		if changed <= shownLimit {
			r.revisionReceiptRow(&details, i+1, code, old, next)
		}
	}
	if visible > 0 {
		fmt.Fprintf(text, "\n\n%s: %d", r.revisionText(
			"Warning: previously excluded receipt rows that will become visible in expense details",
			"Внимание: ранее исключённые позиции, которые станут видны в деталях расхода"), visible)
	}
	if changed > 0 {
		fmt.Fprintf(text, "\n\n%s: %d", r.revisionText("Receipt rows changed", "Изменено строк чека"), changed)
		text.WriteString(details.String())
	}
	if changed > shownLimit {
		fmt.Fprintf(text, r.revisionText("\n… and %d more", "\n… и ещё %d"), changed-shownLimit)
	}
}

func (r request) revisionReceiptRow(text *strings.Builder, number int, code string, before, after *domain.ReceiptLine) {
	var name string
	switch {
	case before == nil:
		name = revisionPreviewText(after.Item.Name, 80)
	case after == nil || before.Item.Name == after.Item.Name:
		name = revisionPreviewText(before.Item.Name, 80)
	default:
		name = revisionPreviewText(before.Item.Name, 80) + " → " + revisionPreviewText(after.Item.Name, 80)
	}
	oldCount, oldAmount := revisionPortion(before, code)
	newCount, newAmount := revisionPortion(after, code)
	labels := r.receiptLabels()
	included := fmt.Sprintf(labels.included, oldAmount+" → "+newAmount)
	fmt.Fprintf(text, "\n• %d. %s: %s → %s · %s", number, name, oldCount, newCount, included)
	if before != nil && after != nil && before.Item.Amount != after.Item.Amount {
		fmt.Fprintf(text, " · %s: %s → %s", labels.amount, money(before.Item.Amount, code), money(after.Item.Amount, code))
	}
}

func revisionPortion(row *domain.ReceiptLine, code string) (count, amount string) {
	if row == nil {
		return "—", money(0, code)
	}
	count = fmt.Sprintf("%d/%d", row.Kept, row.Item.Units())
	if row.Kept == 0 {
		return count, money(0, code)
	}
	portion, err := row.Item.Portion(row.Kept)
	if err != nil {
		return count, "—"
	}
	return count, money(portion.Amount, code)
}

func revisionPreviewText(text string, maxRunes int) string {
	// Legacy drafts may exceed current limits. Bound only user text, not warnings.
	for i := range text {
		if maxRunes == 0 {
			return line(text[:i]) + "…"
		}
		maxRunes--
	}
	return line(text)
}

func (r request) revisionNoChanges() string {
	return r.revisionText("No changes to save.", "Нет изменений для сохранения.")
}

func (r request) revisionSuccess(op string) string {
	switch op {
	case "delete":
		return r.revisionText("Expense deleted.", "Расход удалён.")
	case "restore":
		return r.revisionText("Expense restored.", "Расход восстановлен.")
	case "revert":
		return r.revisionText("Expense reverted to the earlier version.", "Предыдущая версия расхода восстановлена.")
	default:
		return r.revisionText("Changes saved.", "Изменения сохранены.")
	}
}
