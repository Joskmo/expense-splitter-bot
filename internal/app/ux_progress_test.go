package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/app"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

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
	h.bot = app.New(h.db, wire, &h.scan, contractUsername)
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
