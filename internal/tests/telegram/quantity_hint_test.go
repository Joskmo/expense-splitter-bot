package telegram_test

import (
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestReceiptPreviewQuantityHint(t *testing.T) {
	for _, lang := range []string{"ru", "en"} {
		t.Run(lang, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			h.click(contractOwner, "lang:"+lang)
			h.scan.items = []domain.Item{
				{Name: "Soda", Amount: 41994, Quantity: 6},
				{Name: "Tea", Amount: 100, Quantity: 1},
			}
			h.click(contractOwner, "scan:"+id)
			d := h.photo("file")

			for _, symbol := range []string{"−", "+"} {
				if !strings.Contains(d.text, symbol) {
					t.Errorf("receipt preview is missing the %q control hint: %q", symbol, d.text)
				}
			}

			foundTea := false
			for _, line := range strings.Split(d.text, "\n") {
				if !strings.Contains(line, "Tea") {
					continue
				}
				foundTea = true
				if strings.Contains(line, "1/1") {
					t.Errorf("Tea line shows redundant quantity: %q", line)
				}
			}
			if !foundTea {
				t.Errorf("receipt preview is missing the Tea line: %q", d.text)
			}
		})
	}
}
