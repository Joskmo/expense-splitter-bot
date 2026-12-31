package app_test

import (
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func TestContractScanPrompt(t *testing.T) {
	for _, tc := range []struct {
		language      string
		currencyLabel string
		disclosures   []string
	}{
		{
			language:      "en-US",
			currencyLabel: "Event currency (ISO): ",
			disclosures: []string{
				"whole receipt as a photo or a PNG/JPEG file",
				"first reads the QR code locally",
				"if fiscal lookup is enabled",
				"only the fiscal data from the QR code to proverkacheka.com",
				"only for RUB receipts",
				"photo goes to OpenAI only if the bot can't get the list of items",
				"enter the expense manually instead",
			},
		},
		{
			language:      "ru-RU",
			currencyLabel: "Валюта события (ISO): ",
			disclosures: []string{
				"чек целиком: фото или файл PNG/JPEG",
				"сначала бот считывает QR-код локально",
				"если включена проверка чеков",
				"на proverkacheka.com только фискальные данные из QR-кода",
				"только для чеков в RUB",
				"фото отправляется в OpenAI, только если не удалось получить список позиций",
				"можно ввести расход вручную",
			},
		},
	} {
		for _, code := range []string{"RUB", "JPY"} {
			t.Run(tc.language+"/"+code, func(t *testing.T) {
				h := newContractHarness(t)
				id := h.seed()
				if code != "RUB" {
					h.update(id, func(e *domain.Event) error { return e.SetCurrency(contractOwner, code) })
				}

				prompt := h.step(telegram.Update{UserID: contractOwner, Language: tc.language, Data: "scan:" + id})
				prompt.contains(t, tc.currencyLabel+code)
				prompt.contains(t, tc.disclosures...)
				prompt.button(t, "spend:"+id)
				if strings.Contains(prompt.text, "%!") {
					t.Errorf("scan prompt contains a formatting error: %q", prompt.text)
				}
			})
		}
	}
}
