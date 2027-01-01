package telegram_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestUXPolishEmptyDashboard(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	reply := h.click(contractOwner, "open:"+id)
	reply.contains(t, "Weekend Picnic", "RUB", "Invite someone")
	if count := strings.Count(reply.text, "0.00"); count > 1 {
		t.Errorf("empty dashboard shows %d zero amounts; want at most one: %q", count, reply.text)
	}
}

func TestUXPolishDashboardLeadsWithPersonalBalance(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.update(id, func(e *domain.Event) error {
		seat, err := e.Add(contractOwner, "Jamie Guest", 0)
		if err != nil {
			return err
		}
		now := time.Now()
		token, err := e.Issue(contractOwner, seat, now)
		if err != nil {
			return err
		}
		if err := e.Claim(contractGuest, token, now); err != nil {
			return err
		}
		return e.Record(contractOwner, "polish-expense", 1200, "Picnic food", nil)
	})

	owner := h.click(contractOwner, "open:"+id)
	assertUXText(t, owner.text, `You are owed 6\.00[^\n]*\n\nTotal spent: 12\.00`, "net owed before the breakdown")
	owner.contains(t, "You paid: 12.00", "Your share: 6.00")

	guest := h.click(contractGuest, "open:"+id)
	assertUXText(t, guest.text, `You owe 6\.00[^\n]*\n\nTotal spent: 12\.00`, "net due before the breakdown")
	guest.contains(t, "Your share: 6.00")
	if strings.Contains(guest.text, "You paid: 0.00") {
		t.Errorf("dashboard shows a zero payment: %q", guest.text)
	}
}

func TestUXPolishDashboardButtonsAreCompact(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	actions := []string{"spend", "scan", "balance", "history", "people", "manage"}
	for _, tc := range []struct {
		language string
		labels   []string
	}{
		{"en", []string{"➕ Expense", "📷 Receipt", "⚖️ Balance", "🧾 History", "👥 People", "⚙ Settings"}},
		{"ru", []string{"➕ Расход", "📷 Чек", "⚖️ Баланс", "🧾 История", "👥 Участники", "⚙ Настройки"}},
	} {
		t.Run(tc.language, func(t *testing.T) {
			h.click(contractOwner, "lang:"+tc.language)
			dashboard := h.click(contractOwner, "open:"+id)
			more := h.click(contractOwner, dashboard.button(t, "more:"+id).Data)
			for i, action := range actions {
				reply := dashboard
				if action == "people" || action == "manage" {
					reply = more
				}
				if got := reply.button(t, action+":"+id).Text; got != tc.labels[i] {
					t.Errorf("%s button = %q, want %q", action, got, tc.labels[i])
				}
			}
		})
	}
}

func TestUXPolishReceiptPreview(t *testing.T) {
	for _, tc := range []struct {
		language, summary, selected, save, cancel string
	}{
		{"en", "Page 1 of 2 · Kept 8/8", "Included amount:", "Save", "Cancel"},
		{"ru", "Страница 1 из 2 · Учтено 8/8", "Сумма к учёту:", "Сохранить", "Отмена"},
	} {
		t.Run(tc.language, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			h.scan.items = receiptUXItems
			wire := &uxNavWire{contractWire: &h.wire, send: h.wire.Send}
			h.bot = newTestBot(h.db, wire, &h.scan, contractUsername)
			h.click(contractOwner, "lang:"+tc.language)
			h.click(contractOwner, "scan:"+id)
			first := h.photo("polish-receipt")
			first.contains(t, tc.summary, "108.00 RUB")
			if strings.Count(first.text, "108.00") != 1 || strings.Count(first.text, "RUB") != 1 || strings.Contains(first.text, tc.selected) {
				t.Errorf("all-included preview should show just one total and currency: %q", first.text)
			}
			if len(wire.rows) < 5 {
				t.Fatalf("want at least five item rows; got %v", wire.rows)
			}
			for i, item := range receiptUXItems[:5] {
				bodyLine := fmt.Sprintf("%d. %s — %s\n", i+1, item.Name, domain.FormatMoney(item.Amount, "RUB"))
				first.contains(t, bodyLine)
				if want := receiptUXItem(t, first, i+1, true); wire.rows[i][0].Data != want {
					t.Errorf("row %d does not start with the matching item button: %v", i+1, wire.rows[i])
				}
			}
			if len(wire.rows) != 8 || !strings.Contains(wire.rows[5][0].Text, "→") ||
				wire.rows[6][0].Text != tc.save+" 108.00 RUB" || wire.rows[7][0].Text != tc.cancel {
				t.Errorf("want five item rows, pager, Save with currency, then Cancel; got %v", wire.rows)
			}
			_, hint, _ := strings.Cut(first.text, "108.00 RUB\n\n")
			if !strings.Contains(hint, "2, 3") || !strings.Contains(hint, "0") || strings.Contains(hint, "\n") || len([]rune(hint)) > 80 {
				t.Errorf("want a short, single-line hint with text input and reset: %q", hint)
			}

			selected := h.click(contractOwner, receiptUXItem(t, first, 2, true))
			selected.contains(t, strings.Replace(tc.summary, "8/8", "7/8", 1), "108.00 RUB", tc.selected+" 97.00")
			if strings.Count(selected.text, "RUB") != 1 {
				t.Errorf("selected preview repeats the currency: %q", selected.text)
			}
			if tc.language == "en" {
				if save := selected.confirmation(t); save.Text != "Save 97.00 RUB" {
					t.Errorf("selected confirmation label = %q", save.Text)
				}
			}
		})
	}
}

func TestUXPolishExpenseSuccessUsesOneCurrency(t *testing.T) {
	for _, tc := range []struct {
		language, line string
	}{
		{"en", "Saved: Picnic food — 19.46 RUB · your share: 9.73"},
		{"ru", "Сохранено: Picnic food — 19.46 RUB · ваша доля: 9.73"},
	} {
		t.Run(tc.language, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			h.update(id, func(e *domain.Event) error {
				_, err := e.Add(contractOwner, "Jamie Guest", 0)
				return err
			})
			h.click(contractOwner, "lang:"+tc.language)
			h.click(contractOwner, "spend:"+id)
			saved := h.text(contractOwner, "19.46 Picnic food")
			first, _, _ := strings.Cut(strings.TrimSpace(saved.text), "\n")
			if first != tc.line {
				t.Errorf("success line = %q, want %q", first, tc.line)
			}
			h.click(contractOwner, "history:"+id).contains(t, "19.46 RUB (₽)")
			h.click(contractOwner, "balance:"+id).contains(t, "9.73 RUB (₽)")
		})
	}
}
