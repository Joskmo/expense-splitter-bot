package telegram_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestContractScanPrompt(t *testing.T) {
	for _, tc := range []struct {
		language      string
		currencyLabel string
		promptCues    []string
		fallback      string
		disclosures   []string
	}{
		{
			language:      "en-US",
			currencyLabel: "Event currency (ISO): ",
			promptCues:    []string{"photo", "file", "png", "jpeg", "qr", "local", "openai", "manual"},
			fallback:      `fallback|only if|only when|only as a backup|otherwise`,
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
			promptCues:    []string{"фото", "файл", "png", "jpeg", "qr", "локальн", "openai", "вручную"},
			fallback:      `только если|только при|если .+ не |иначе|резерв`,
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
				if n := utf8.RuneCountInString(prompt.text); n >= 275 {
					t.Errorf("scan prompt has %d runes; want fewer than 275", n)
				}
				prompt.contains(t, code)
				short := strings.ToLower(prompt.text)
				for _, cue := range tc.promptCues {
					if !strings.Contains(short, cue) {
						t.Errorf("short scan prompt misses %q: %q", cue, prompt.text)
					}
				}
				assertUXText(t, short, `(?s)qr.*openai`, "QR before OpenAI")
				assertUXText(t, short, tc.fallback, "fallback condition for OpenAI")
				prompt.button(t, "spend:"+id)
				if strings.Contains(prompt.text, "%!") {
					t.Errorf("scan prompt contains a formatting error: %q", prompt.text)
				}

				privacy := prompt.button(t, "privacy:"+id)
				details := h.step(telegram.Update{UserID: contractOwner, Language: tc.language, Data: privacy.Data})
				details.contains(t, "proverkacheka.com")
				combined := contractReply{text: prompt.text + "\n" + details.text}
				combined.contains(t, tc.currencyLabel+code)
				combined.contains(t, tc.disclosures...)
				if strings.Contains(details.text, "%!") {
					t.Errorf("scan privacy details contain a formatting error: %q", details.text)
				}
				back := details.button(t, "scan:"+id)
				returned := h.step(telegram.Update{UserID: contractOwner, Language: tc.language, Data: back.Data})
				returned.button(t, "privacy:"+id)
			})
		}
	}
}
