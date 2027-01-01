package telegram_test

import (
	"encoding/json"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
)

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
