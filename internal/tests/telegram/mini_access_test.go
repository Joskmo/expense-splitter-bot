package telegram_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestMiniJoinedGuestAccess(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, h.db)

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
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, h.db)
	unknown := miniapp.MiniUser{ID: 30, Name: "Unknown", Language: "en"}

	requireMiniAccessDenied(t, h.bot, unknown, miniapp.MiniInput{Action: "list"})
	requireMiniAccessDenied(t, h.bot, unknown, miniapp.MiniInput{Action: "open", EventID: string(id)})
}

func TestMiniWithoutACLIsDisabled(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, nil)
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

func requireMiniAccessDenied(t *testing.T, bot *bot.Bot, u miniapp.MiniUser, in miniapp.MiniInput) {
	t.Helper()
	_, err := bot.Mini(t.Context(), u, in)
	if err != miniapp.MiniError("denied") {
		t.Fatalf("%s as user %d: err=%v; want denied", in.Action, u.ID, err)
	}
}

func TestMiniAdminContract(t *testing.T) {
	const accountID, otherID, unknownID int64 = 20, 21, 987654321

	h := newContractHarness(t)
	h.seed()
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, h.db)
	h.db.SetUser(t.Context(), accountID, false, contractOwner)
	h.db.SetUser(t.Context(), otherID, false, contractOwner)

	call := func(t *testing.T, uid int64, action string, account int64) (map[string]json.RawMessage, error) {
		t.Helper()
		payload, err := json.Marshal(struct {
			Action  string `json:"action"`
			Account int64  `json:"account,omitempty"`
		}{Action: action, Account: account})
		if err != nil {
			t.Fatal(err)
		}
		var in miniapp.MiniInput
		if err := json.Unmarshal(payload, &in); err != nil {
			t.Fatal(err)
		}
		out, callErr := h.bot.Mini(t.Context(), miniapp.MiniUser{ID: uid}, in)
		data, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		return fields, callErr
	}
	allow := func(t *testing.T, uid int64, action string, account int64) map[string]json.RawMessage {
		t.Helper()
		fields, err := call(t, uid, action, account)
		if err != nil {
			t.Fatalf("%s by %d for %d: %v", action, uid, account, err)
		}
		return fields
	}
	deny := func(t *testing.T, uid int64, action string, account int64) map[string]json.RawMessage {
		t.Helper()
		fields, err := call(t, uid, action, account)
		if err == nil {
			t.Errorf("%s by %d for %d succeeded, want denial", action, uid, account)
		}
		return fields
	}
	omit := func(t *testing.T, fields map[string]json.RawMessage, keys ...string) {
		t.Helper()
		for _, key := range keys {
			if value, ok := fields[key]; ok {
				t.Errorf("%s = %s, want field omitted", key, value)
			}
		}
	}
	checkAccount := func(t *testing.T, fields map[string]json.RawMessage, id int64, blocked bool) {
		t.Helper()
		var accounts []struct {
			ID        int64   `json:"id"`
			Name      *string `json:"name"`
			Blocked   *bool   `json:"blocked"`
			Guest     *bool   `json:"guest"`
			Requested *bool   `json:"requested"`
		}
		if err := json.Unmarshal(fields["accounts"], &accounts); err != nil {
			t.Fatalf("decode accounts: %v", err)
		}
		found := false
		for _, account := range accounts {
			if account.ID == contractOwner {
				t.Error("adminList includes the current admin")
			}
			if account.ID != id {
				continue
			}
			found = true
			if account.Name == nil || account.Blocked == nil || account.Guest == nil || account.Requested == nil {
				t.Fatalf("account %d is missing a required field: %s", id, fields["accounts"])
			}
			if *account.Blocked != blocked || *account.Guest || *account.Requested {
				t.Errorf("account %d: blocked=%t guest=%t requested=%t; want %t, false, false",
					id, *account.Blocked, *account.Guest, *account.Requested, blocked)
			}
		}
		if !found {
			t.Errorf("adminList is missing account %d", id)
		}
	}

	t.Run("regular lists omit account data", func(t *testing.T) {
		fields := allow(t, contractOwner, "list", 0)
		if string(fields["admin"]) != "true" {
			t.Errorf("admin = %s, want true", fields["admin"])
		}
		omit(t, fields, "accounts", "capacity")
		omit(t, allow(t, accountID, "list", 0), "admin", "accounts", "capacity")
	})

	t.Run("admin list shows accounts and capacity", func(t *testing.T) {
		fields := allow(t, contractOwner, "adminList", 0)
		var capacity int
		if err := json.Unmarshal(fields["capacity"], &capacity); err != nil {
			t.Fatalf("decode capacity: %v", err)
		}
		if capacity != 50 {
			t.Errorf("capacity = %d, want 50", capacity)
		}
		checkAccount(t, fields, accountID, false)
	})

	t.Run("non-admin cannot list or block accounts", func(t *testing.T) {
		omit(t, deny(t, accountID, "adminList", 0), "admin", "accounts", "capacity")
		omit(t, deny(t, accountID, "adminBlock", otherID), "admin", "accounts", "capacity")
		allow(t, otherID, "list", 0)
	})

	t.Run("invalid targets and transitions are denied", func(t *testing.T) {
		deny(t, contractOwner, "adminBlock", contractOwner)
		deny(t, contractOwner, "adminRestore", unknownID)
		deny(t, contractOwner, "adminApprove", unknownID)
		deny(t, contractOwner, "adminApprove", accountID)
		allow(t, contractOwner, "list", 0)
	})

	t.Run("block and restore change Mini App access", func(t *testing.T) {
		allow(t, contractOwner, "adminBlock", accountID)
		deny(t, accountID, "list", 0)
		checkAccount(t, allow(t, contractOwner, "adminList", 0), accountID, true)
		deny(t, contractOwner, "adminBlock", accountID)

		allow(t, contractOwner, "adminRestore", accountID)
		omit(t, allow(t, accountID, "list", 0), "admin", "accounts", "capacity")
		checkAccount(t, allow(t, contractOwner, "adminList", 0), accountID, false)
		deny(t, contractOwner, "adminRestore", accountID)
	})
}
