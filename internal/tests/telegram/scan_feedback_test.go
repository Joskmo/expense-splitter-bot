package telegram_test

import (
	"context"
	"errors"
	"slices"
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

const uxProgressMessageID int64 = 810

type uxProgressWire struct {
	*contractWire
	progressErr   error
	calls         []string
	progress      contractMessage
	edited        contractMessage
	editMessageID int64
}

func (w *uxProgressWire) Progress(_ context.Context, uid int64, text string) (int64, error) {
	w.calls = append(w.calls, "progress")
	w.progress = contractMessage{uid: uid, contractReply: contractReply{text: text}}
	if w.progressErr != nil {
		return 0, w.progressErr
	}
	return uxProgressMessageID, nil
}

func (w *uxProgressWire) Photo(ctx context.Context, id string) ([]byte, error) {
	w.calls = append(w.calls, "download")
	return w.contractWire.Photo(ctx, id)
}

func (w *uxProgressWire) Edit(_ context.Context, uid, mid int64, text string, rows [][]telegram.Button) error {
	w.calls = append(w.calls, "edit")
	w.editMessageID = mid
	w.edited = contractMessage{uid: uid, contractReply: contractReply{text: text}}
	for _, row := range rows {
		w.edited.buttons = append(w.edited.buttons, row...)
	}
	return nil
}

func (w *uxProgressWire) Send(ctx context.Context, uid int64, text string, rows [][]telegram.Button) error {
	w.calls = append(w.calls, "send")
	return w.contractWire.Send(ctx, uid, text, rows)
}

func newUXProgressHarness(t *testing.T, progressErr error) (*contractHarness, *uxProgressWire) {
	t.Helper()
	h := newContractHarness(t)
	wire := &uxProgressWire{contractWire: &h.wire, progressErr: progressErr}
	h.bot = newTestBot(h.db, wire, &h.scan, contractUsername)
	return h, wire
}

func TestUXReceiptProgressDelivery(t *testing.T) {
	for _, tc := range []struct {
		name        string
		progressErr error
		wantCalls   []string
	}{
		{name: "edits the progress message", wantCalls: []string{"progress", "download", "edit"}},
		{name: "sends the preview when progress fails", progressErr: errors.New("progress send failed"), wantCalls: []string{"progress", "download", "send"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const fileID = "receipt-photo"
			const itemName = "Lemon tart"
			h, wire := newUXProgressHarness(t, tc.progressErr)
			id := h.seed()
			h.scan.items = []domain.Item{{Name: itemName, Amount: 425}}
			prompt := h.click(contractOwner, "scan:"+id)
			if prompt.err != nil {
				t.Fatal(prompt.err)
			}
			prompt.button(t, "spend:"+id)
			if !slices.Equal(wire.calls, []string{"send"}) {
				t.Fatalf("scan prompt calls = %v, want [send]", wire.calls)
			}
			wire.calls = nil
			before := len(h.wire.sent)

			reply := h.step(telegram.Update{UserID: contractOwner, MessageID: 811, PhotoID: fileID})
			if reply.err != nil {
				t.Fatal(reply.err)
			}
			if !slices.Equal(wire.calls, tc.wantCalls) {
				t.Fatalf("photo calls = %v, want %v", wire.calls, tc.wantCalls)
			}
			if !slices.Equal(h.wire.downloads, []string{fileID}) || !slices.Equal(h.scan.photos, []string{"receipt bytes"}) {
				t.Fatalf("downloads = %q, scanner inputs = %q", h.wire.downloads, h.scan.photos)
			}
			if wire.progress.uid != contractOwner {
				t.Errorf("progress recipient = %d, want %d", wire.progress.uid, contractOwner)
			}
			wire.progress.contains(t, "Reading the receipt")

			sent := h.wire.sent[before:]
			preview := wire.edited
			if tc.progressErr == nil {
				if len(sent) != 0 || wire.editMessageID != uxProgressMessageID {
					t.Fatalf("normal sends = %d, edited message ID = %d; want 0 sends and edit of %d", len(sent), wire.editMessageID, uxProgressMessageID)
				}
			} else {
				if len(sent) != 1 {
					t.Fatalf("normal sends = %d, want 1", len(sent))
				}
				preview = sent[0]
			}
			if preview.uid != contractOwner {
				t.Errorf("preview recipient = %d, want %d", preview.uid, contractOwner)
			}
			preview.contains(t, itemName, "4.25")
			for _, label := range []string{"Save", itemName, "Cancel"} {
				button := preview.labeled(t, label)
				if len(button.Data) == 0 || len(button.Data) > 64 {
					t.Errorf("invalid callback data for %q: %q", button.Text, button.Data)
				}
			}
		})
	}
}

func TestUXUnsolicitedPhotoDoesNotStartProgressOrDownload(t *testing.T) {
	h, wire := newUXProgressHarness(t, nil)
	h.seed()

	reply := h.photo("unsolicited-photo")
	if reply.err != nil {
		t.Fatal(reply.err)
	}
	if !slices.Equal(wire.calls, []string{"send"}) {
		t.Fatalf("unsolicited photo calls = %v, want only a guidance send", wire.calls)
	}
	reply.button(t, "events")
}
