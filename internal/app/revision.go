package app

import (
	"errors"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	revOpen actionKind = 150 + iota
	revDetail
	revEdit
	revDelete
	revRestore
	revChanges
	revRevert
	revConfirm
	revCancel
	revAmount
	revComment
	revSave
	revBackDraft
)

type revision struct {
	key         string
	version     int
	from        int
	editorPage  int
	draft       domain.ExpenseDraft
	op          string
	changeIndex int
}

func (r request) revisionAction(d *dialogue, a action) error {
	if d.revision == nil {
		return r.stale()
	}
	v := *d.revision
	switch a.kind {
	case revOpen:
		e := r.loadEvent(d.eventID, false)
		if e == nil {
			return r.revisionDenied()
		}
		if e.CurrencyCode() != d.currency || a.member < 0 || a.member >= len(e.Expenses) {
			return r.revisionStale(e.ID)
		}
		x := &e.Expenses[a.member]
		return r.expenseDetail(e, revision{key: x.Key, version: x.Version(), from: v.from}, 0, "")
	case revConfirm:
		return r.revisionConfirm(d.eventID, d.currency, v)
	}

	e, x, err := r.revisionCurrent(d.eventID, d.currency, v)
	if e == nil {
		return err
	}
	location := revision{key: v.key, version: v.version, from: v.from}
	switch a.kind {
	case revDetail:
		return r.expenseDetail(e, location, a.member, "")
	case revCancel:
		return r.expenseDetail(e, location, 0, "")
	case revChanges:
		return r.expenseChanges(e, location, a.member)
	}
	if !r.revisionIsPayer(e, x) {
		return r.revisionDenied()
	}
	if x.Deleted && a.kind != revRestore {
		return r.revisionStale(e.ID)
	}
	switch a.kind {
	case revEdit:
		location.op, location.draft = "edit", x.Draft()
		location.editorPage = receiptEditorStartPage(location.draft.Lines, a.member)
		return r.revisionEditDraft(e.ID, d.currency, location)
	case revBackDraft:
		return r.revisionEditDraft(e.ID, d.currency, v)
	case revAmount:
		return r.revisionManual(d.eventID, d.currency, v, revisionAmountStep, "")
	case revComment:
		return r.revisionManual(d.eventID, d.currency, v, revisionCommentStep, "")
	case revDelete:
		location.op = "delete"
		return r.revisionReview(e, x, location)
	case revRestore:
		location.op = "restore"
		return r.revisionReview(e, x, location)
	case revRevert:
		location.op, location.changeIndex = "revert", a.member
		return r.revisionReview(e, x, location)
	case revSave:
		return r.revisionReview(e, x, v)
	}
	return r.revisionStale(e.ID)
}

func receiptEditorStartPage(lines []domain.ReceiptLine, detailPage int) int {
	if detailPage <= 0 {
		return 0
	}
	// Detail pages count included rows; the editor counts all original rows.
	remaining := detailPage * historyDetailPageSize
	for i, line := range lines {
		if line.Kept == 0 {
			continue
		}
		if remaining == 0 {
			return i / receiptPageSize
		}
		remaining--
	}
	return 0
}

func (r request) revisionCurrent(id, code string, v revision) (*domain.Event, *domain.Expense, error) {
	e := r.loadEvent(id, false)
	if e == nil {
		return nil, nil, r.revisionDenied()
	}
	x := revisionExpense(e, v.key)
	if e.CurrencyCode() != code || x == nil || x.Version() != v.version {
		return nil, nil, r.revisionStale(id)
	}
	return e, x, nil
}

func revisionExpense(e *domain.Event, key string) *domain.Expense {
	for i := range e.Expenses {
		if e.Expenses[i].Key == key {
			return &e.Expenses[i]
		}
	}
	return nil
}

func (r request) revisionIsPayer(e *domain.Event, x *domain.Expense) bool {
	viewer, active := e.MemberFor(r.u.UserID)
	return active && viewer.ID == x.Payer
}

func (r request) revisionDenied() error {
	r.clear()
	return r.denied()
}

func (r request) revisionStale(id string) error {
	r.clear()
	return r.sayNew(r.m.stale, eventButton(r.m.history, "history", id))
}

func (r request) revisionExpiredAction(id string) error {
	if r.loadEvent(id, false) == nil {
		return r.revisionDenied()
	}
	// An old callback must not invalidate the current keyboard or resume its draft.
	return r.sayNew(r.m.stale, eventButton(r.m.history, "history", id))
}

func (r request) revisionConfirm(id, code string, v revision) error {
	// Consume the confirmation even if the repository or the reply fails.
	r.clear()
	var updated *domain.Event
	err := r.updateEvent(id, false, func(e *domain.Event) error {
		if e.CurrencyCode() != code {
			return domain.ErrCurrencyMismatch
		}
		now := time.Now().UTC()
		var changeErr error
		switch v.op {
		case "edit":
			changeErr = e.Revise(r.u.UserID, v.key, v.version, v.draft, now)
		case "delete", "restore":
			changeErr = e.SetDeleted(r.u.UserID, v.key, v.version, v.op == "delete", now)
		case "revert":
			changeErr = e.Revert(r.u.UserID, v.key, v.version, v.changeIndex, now)
		default:
			return domain.ErrExpenseStale
		}
		if changeErr != nil {
			return errors.Join(errInput, changeErr)
		}
		updated = e
		return nil
	})

	switch {
	case err == nil:
		v = revision{key: v.key, version: revisionExpense(updated, v.key).Version(), from: v.from, op: v.op}
		return r.expenseDetail(updated, v, 0, r.revisionSuccess(v.op))
	case errors.Is(err, errDenied), errors.Is(err, domain.ErrExpenseDenied):
		return r.revisionDenied()
	case errors.Is(err, domain.ErrExpenseStale), errors.Is(err, domain.ErrCurrencyMismatch):
		return r.revisionExpiredAction(id)
	case errors.Is(err, errInput):
		e, _, replyErr := r.revisionCurrent(id, code, v)
		if e == nil {
			return replyErr
		}
		notice := r.revisionText("Expense not changed. Check the draft and try again.", "Расход не изменён. Проверьте черновик и попробуйте снова.")
		if errors.Is(err, domain.ErrExpenseUnchanged) {
			notice = r.revisionNoChanges()
		}
		return r.expenseDetail(e, revision{key: v.key, version: v.version, from: v.from}, 0, notice)
	default:
		return r.storageError()
	}
}
