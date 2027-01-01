package telegram_test

import (
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestContractCurrencyFollowsNewEventLanguageTag(t *testing.T) {
	for _, tc := range []struct {
		language string
		want     string
	}{
		{"en-US", "USD"},
		{"en-GB", "GBP"},
		{"ja-JP", "JPY"},
	} {
		t.Run(tc.language, func(t *testing.T) {
			h := newContractHarness(t)
			h.click(contractOwner, "new")
			created := h.step(telegram.Update{UserID: contractOwner, Language: tc.language, Text: "Trip"})
			created.contains(t, tc.want)
		})
	}
}

func TestContractCurrencyOwnerChangePersists(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	legacy := h.click(contractOwner, "spend:"+id)
	legacy.contains(t, "RUB")

	h.click(contractOwner, "currency:"+id)
	h.text(contractOwner, " jpy ")
	h.reopen()

	event := h.event(id)
	if got := event.CurrencyCode(); got != "JPY" {
		t.Fatalf("reopened event currency = %q, want JPY", got)
	}
	prompt := h.click(contractOwner, "spend:"+id)
	prompt.contains(t, "JPY")
}

func TestContractCurrencyRejectsInvalidCode(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.click(contractOwner, "currency:"+id)
	h.text(contractOwner, "XXX")

	event := h.event(id)
	if got := event.CurrencyCode(); got != "RUB" {
		t.Fatalf("event currency after invalid input = %q, want RUB", got)
	}
}

func TestContractCurrencyRejectsForgedChange(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	outsider := int64(contractOwner) + 1000
	h.click(outsider, "currency:"+id)
	h.text(outsider, "JPY")

	event := h.event(id)
	if got := event.CurrencyCode(); got != "RUB" {
		t.Fatalf("event currency after forged change = %q, want RUB", got)
	}
}

func TestContractCurrencyCannotChangeAfterExpense(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.click(contractOwner, "currency:"+id)
	h.update(id, func(e *domain.Event) error {
		return e.Record(contractOwner, "first-expense", 1200, "Lunch", nil)
	})
	h.text(contractOwner, "JPY")

	event := h.event(id)
	if got := event.CurrencyCode(); got != "RUB" {
		t.Fatalf("event currency after first expense = %q, want RUB", got)
	}
}

func TestContractCurrencyManualSpend(t *testing.T) {
	for _, tc := range []struct {
		name     string
		currency string
		changeTo string
		amount   string
		recorded bool
	}{
		{"whole yen", "JPY", "", "42", true},
		{"fractional yen rejected", "JPY", "", "42.01", false},
		{"three dinar decimal places", "KWD", "", "42.123", true},
		// A whole amount is valid in both currencies; only the stale prompt should fail.
		{"stale prompt rejected", "JPY", "RUB", "42", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			h.update(id, func(e *domain.Event) error {
				return e.SetCurrency(contractOwner, tc.currency)
			})
			prompt := h.click(contractOwner, "spend:"+id)
			prompt.contains(t, tc.currency)
			if tc.changeTo != "" {
				h.update(id, func(e *domain.Event) error {
					return e.SetCurrency(contractOwner, tc.changeTo)
				})
			}
			h.text(contractOwner, tc.amount+" Lunch")

			h.update(id, func(e *domain.Event) error {
				snapshot := *e
				if err := snapshot.SetCurrency(contractOwner, "GBP"); (err != nil) != tc.recorded {
					t.Errorf("currency change after spend attempt: %v (want expense recorded: %t)", err, tc.recorded)
				}
				return nil
			})
		})
	}
}
