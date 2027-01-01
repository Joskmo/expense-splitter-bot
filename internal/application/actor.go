package application

import (
	"context"
	"reflect"

	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const MaxAdminID = 4503599627370495

func HasAccessStore(store access.Reader) bool {
	return hasDependency(store)
}

func hasDependency(dep any) bool {
	if dep == nil {
		return false
	}
	v := reflect.ValueOf(dep)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return !v.IsNil()
	default:
		return true
	}
}

type Actor struct {
	ID            int64
	Name          string
	Language      string
	Guest         bool
	HostRequested bool
	Scopes        map[string]bool
}

// LookupActor replaces the actor's role and scopes with the current ACL state.
func LookupActor(ctx context.Context, acl access.Reader, adminID int64, a Actor) (actor Actor, found bool, blocked bool, err error) {
	a.Guest, a.HostRequested, a.Scopes = false, false, nil
	if !HasAccessStore(acl) || adminID <= 0 || adminID > MaxAdminID {
		return a, false, false, ErrUnavailable
	}
	if a.ID == adminID {
		return a, true, false, nil
	}
	user, found, err := acl.User(ctx, a.ID)
	if err != nil || !found {
		return a, false, false, err
	}
	if user.Blocked || !user.Guest {
		return a, true, user.Blocked, nil
	}
	ids, err := acl.GuestEvents(ctx, a.ID)
	if err != nil {
		return a, false, false, err
	}
	a.Guest, a.HostRequested = true, user.Requested
	a.Scopes = make(map[string]bool, len(ids))
	for _, id := range ids {
		a.Scopes[id] = true
	}
	return a, true, false, nil
}

func (a Actor) AllowsEvent(id string) bool { return !a.Guest || a.Scopes[id] }

func (a Actor) CanAccess(e *domain.Event, owner bool) bool {
	if e == nil || !a.AllowsEvent(e.ID) || (owner && a.Guest) {
		return false
	}
	_, active := e.MemberFor(a.ID)
	return active && (!owner || e.Owner == a.ID)
}

func (a Actor) CanPurge(e *domain.Event, x *domain.Expense) bool {
	if e == nil || x == nil || !x.IsReceipt() || !a.AllowsEvent(e.ID) {
		return false
	}
	viewer, active := e.MemberFor(a.ID)
	return active && (viewer.ID == x.Payer || (!a.Guest && a.ID == e.Owner))
}

// IsPayer checks an expense on an event already authorized for access.
func (a Actor) IsPayer(e *domain.Event, x *domain.Expense) bool {
	if e == nil || x == nil {
		return false
	}
	viewer, active := e.MemberFor(a.ID)
	return active && viewer.ID == x.Payer
}
