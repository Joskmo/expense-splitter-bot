package telegram_test

import (
	"testing"
	"time"

	botapp "github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestMiniJoinedGuestAccess(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = botapp.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, h.db)

	var invite string
	var guestSeat int
	h.update(id, func(e *domain.Event) error {
		seat, err := e.Add(contractOwner, "Guest", 0)
		if err != nil {
			return err
		}
		guestSeat = int(seat)
		invite, err = e.Issue(contractOwner, seat, time.Now())
		return err
	})
	h.text(20, "/start "+invite)

	owner := miniapp.MiniUser{ID: contractOwner, Name: "Owner", Language: "en"}
	guest := miniapp.MiniUser{ID: 20, Name: "Guest", Language: "en"}
	open := miniapp.MiniInput{Action: "open", EventID: string(id)}
	joined, err := h.bot.Mini(t.Context(), guest, open)
	if err != nil || joined.Event == nil {
		t.Fatalf("guest open: event=%+v, err=%v", joined.Event, err)
	}
	if joined.Event.ID != string(id) || joined.Event.Me != guestSeat || joined.Event.Owner {
		t.Fatalf("guest event has ID %q, seat %d, owner flag %t; want %q, %d, false", joined.Event.ID, joined.Event.Me, joined.Event.Owner, id, guestSeat)
	}

	t.Run("sees joined event only", func(t *testing.T) {
		other, err := h.bot.Mini(t.Context(), owner, miniapp.MiniInput{
			Action: "create", Title: "Owner-only event", Currency: joined.Event.Currency,
			RequestID: "mini-access-owner-only",
		})
		if err != nil || other.Event == nil || other.Event.ID == "" || other.Event.ID == string(id) {
			t.Fatalf("create separate owner-only event: event=%+v, err=%v", other.Event, err)
		}

		list, err := h.bot.Mini(t.Context(), guest, miniapp.MiniInput{Action: "list"})
		if err != nil {
			t.Fatalf("guest list: %v", err)
		}
		if list.CanCreate || len(list.Events) != 1 || list.Events[0].ID != string(id) || list.Events[0].Owner {
			t.Fatalf("guest list canCreate=%t, events=%+v; want joined event %q only, without owner privileges", list.CanCreate, list.Events, id)
		}
		requireMiniAccessDenied(t, h.bot, guest, miniapp.MiniInput{Action: "open", EventID: other.Event.ID})
	})

	t.Run("cannot use owner actions", func(t *testing.T) {
		days := 7
		if joined.Event.Days == days {
			days = 14
		}
		for _, in := range []miniapp.MiniInput{
			{Action: "create", Title: "Guest cannot create", Currency: joined.Event.Currency, RequestID: "mini-access-guest-create"},
			{Action: "addMember", EventID: string(id), Name: "Extra member"},
			{Action: "settings", EventID: string(id), Days: days},
		} {
			t.Run(in.Action, func(t *testing.T) {
				requireMiniAccessDenied(t, h.bot, guest, in)
			})
		}
	})

	t.Run("records own expense", func(t *testing.T) {
		const amount = 1347
		const comment = "Guest paid for lunch"
		out, err := h.bot.Mini(t.Context(), guest, miniapp.MiniInput{
			Action: "manual", EventID: string(id), Amount: amount, Comment: comment,
			Currency: joined.Event.Currency, RequestID: "mini-access-guest-expense", Token: joined.Event.Token,
		})
		if err != nil || out.Event == nil {
			t.Fatalf("guest manual: event=%+v, err=%v", out.Event, err)
		}
		for _, expense := range out.Event.Expenses {
			if expense.Comment != comment {
				continue
			}
			if expense.Payer != guestSeat || !expense.Mine || expense.Amount != amount || expense.Deleted {
				t.Fatalf("guest expense=%+v; want active own expense of %d minor units on seat %d", expense, amount, guestSeat)
			}
			return
		}
		t.Fatalf("guest expense missing from refreshed event: %+v", out.Event.Expenses)
	})

	t.Run("block revokes reads and writes", func(t *testing.T) {
		before, err := h.bot.Mini(t.Context(), guest, open)
		if err != nil || before.Event == nil {
			t.Fatalf("guest open before block: event=%+v, err=%v", before.Event, err)
		}
		h.db.SetUser(t.Context(), 20, true, contractOwner)

		requireMiniAccessDenied(t, h.bot, guest, miniapp.MiniInput{Action: "list"})
		requireMiniAccessDenied(t, h.bot, guest, open)
		requireMiniAccessDenied(t, h.bot, guest, miniapp.MiniInput{
			Action: "manual", EventID: string(id), Amount: 123, Comment: "Blocked payment",
			Currency: before.Event.Currency, RequestID: "mini-access-blocked-expense", Token: before.Event.Token,
		})
		after, err := h.bot.Mini(t.Context(), owner, open)
		if err != nil || after.Event == nil {
			t.Fatalf("owner open after guest block: event=%+v, err=%v", after.Event, err)
		}
		if len(after.Event.Expenses) != len(before.Event.Expenses) || after.Event.Total != before.Event.Total {
			t.Fatalf("blocked write changed expense count or total: before %d/%d, after %d/%d",
				len(before.Event.Expenses), before.Event.Total, len(after.Event.Expenses), after.Event.Total)
		}
	})
}

func TestMiniUnknownUserDenied(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = botapp.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, h.db)
	unknown := miniapp.MiniUser{ID: 30, Name: "Unknown", Language: "en"}

	requireMiniAccessDenied(t, h.bot, unknown, miniapp.MiniInput{Action: "list"})
	requireMiniAccessDenied(t, h.bot, unknown, miniapp.MiniInput{Action: "open", EventID: string(id)})
}

func TestMiniWithoutACLIsDisabled(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = botapp.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, nil)
	owner := miniapp.MiniUser{ID: contractOwner, Name: "Owner", Language: "en"}

	for _, in := range []miniapp.MiniInput{
		{Action: "list"},
		{Action: "open", EventID: string(id)},
		{Action: "create", Title: "Disabled creation", Currency: "RUB", RequestID: "mini-access-no-acl"},
	} {
		t.Run(in.Action, func(t *testing.T) {
			_, err := h.bot.Mini(t.Context(), owner, in)
			if err != miniapp.MiniError("denied") && err != miniapp.MiniError("unavailable") {
				t.Fatalf("%s without ACL: err=%v; want denied or unavailable", in.Action, err)
			}
		})
	}
}

func requireMiniAccessDenied(t *testing.T, bot *botapp.Bot, u miniapp.MiniUser, in miniapp.MiniInput) {
	t.Helper()
	_, err := bot.Mini(t.Context(), u, in)
	if err != miniapp.MiniError("denied") {
		t.Fatalf("%s as user %d: err=%v; want denied", in.Action, u.ID, err)
	}
}
