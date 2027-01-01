package telegram_test

import (
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestReceiptDraftRejectsRosterChange(t *testing.T) {
	t.Run("Telegram save", func(t *testing.T) {
		h := newContractHarness(t)
		id := h.seed()
		h.click(contractOwner, "scan:"+id)
		h.scan.items = []domain.Item{{Name: "Juice", Amount: 200, Quantity: 1}}
		callback := savedUXButton(t, h.photo("sample"), "Save", true)
		h.update(id, func(e *domain.Event) error {
			_, err := e.Add(contractOwner, "Extra", 0)
			return err
		})

		h.click(contractOwner, callback)
		if got := len(h.event(id).Expenses); got != 0 {
			t.Fatalf("expenses after stale Telegram save = %d, want 0", got)
		}
	})

	t.Run("Mini draft and save", func(t *testing.T) {
		h := newContractHarness(t)
		id := h.seed()
		h.click(contractOwner, "scan:"+id)
		h.scan.items = []domain.Item{{Name: "Juice", Amount: 200, Quantity: 1}}
		callback := savedUXButton(t, h.photo("sample"), "Save", true)
		nonce := strings.Split(callback, ":")[1]
		h.update(id, func(e *domain.Event) error {
			_, err := e.Add(contractOwner, "Extra", 0)
			return err
		})

		miniContractError(t, h.bot, contractOwner, miniapp.MiniInput{
			Action: "draft", EventID: id, DraftID: nonce,
		}, "stale")
		current := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{
			Action: "open", EventID: id,
		}).Event
		miniContractError(t, h.bot, contractOwner, miniapp.MiniInput{
			Action: "save", RequestID: "roster-change-0001", EventID: id, DraftID: nonce,
			Token: current.Token, Currency: current.Currency,
			Lines: []miniapp.MiniLine{{Name: "Juice", Amount: 200, Quantity: 1, Kept: 1}},
		}, "stale")
		if got := len(h.event(id).Expenses); got != 0 {
			t.Fatalf("expenses after stale Mini save = %d, want 0", got)
		}
	})
}
