package telegram_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func miniContractCall(b *bot.Bot, user int64, in miniapp.MiniInput) (miniapp.MiniOutput, error) {
	return b.Mini(context.Background(), miniapp.MiniUser{ID: user, Name: "Mini user", Language: "en"}, in)
}

func miniContractOK(t *testing.T, b *bot.Bot, user int64, in miniapp.MiniInput) miniapp.MiniOutput {
	t.Helper()
	out, err := miniContractCall(b, user, in)
	if err != nil {
		t.Fatalf("%s: %v", in.Action, err)
	}
	if in.Action == "list" {
		if out.Event != nil {
			t.Fatal("list returned event details")
		}
	} else if out.Event == nil || (in.EventID != "" && out.Event.ID != in.EventID) ||
		!slices.Contains(out.Events, out.Event.MiniSummary) {
		t.Fatalf("%s did not return the refreshed event and summary", in.Action)
	}
	return out
}

func miniContractError(t *testing.T, b *bot.Bot, user int64, in miniapp.MiniInput, want miniapp.MiniError) {
	t.Helper()
	if _, err := miniContractCall(b, user, in); !errors.Is(err, want) {
		t.Fatalf("%s as %d: error = %v, want %v", in.Action, user, err, want)
	}
}

func TestMiniChatDraftPrivacyAndReplay(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.update(id, func(e *domain.Event) error {
		_, err := permUXLinkGuest(e)
		return err
	})
	h.click(contractOwner, "scan:"+id)
	h.scan.items = []domain.Item{
		{Name: "Water", Amount: 601, Quantity: 4},
		{Name: "Private gift", Amount: 9900, Quantity: 1},
	}
	callback := savedUXButton(t, h.photo("pic"), "Save", true)
	parts := strings.Split(callback, ":")
	if len(parts) != 3 || parts[0] != "act" || parts[1] == "" {
		t.Fatalf("unexpected chat save callback %q", callback)
	}
	photosBefore := len(h.scan.photos)

	open := miniapp.MiniInput{Action: "open", EventID: id}
	miniContractError(t, h.bot, 999, open, "denied")
	preview := miniapp.MiniInput{Action: "draft", EventID: id, DraftID: parts[1]}
	miniContractError(t, h.bot, permUXGuest, preview, "denied")
	draft := miniContractOK(t, h.bot, contractOwner, preview).Draft
	if draft == nil || draft.ID != preview.DraftID || draft.Number != 0 || draft.Token == "" || len(draft.Lines) != 2 {
		t.Fatalf("invalid chat draft: %+v", draft)
	}
	for i := range draft.Lines {
		line := &draft.Lines[i]
		switch line.Name {
		case "Water":
			line.Kept = 2
		case "Private gift":
			line.Kept = 0
		default:
			t.Fatalf("unexpected draft line %q", line.Name)
		}
	}
	save := miniapp.MiniInput{Action: "save", EventID: id, DraftID: draft.ID, Version: draft.Version,
		Lines: draft.Lines, Currency: "RUB", Token: draft.Token, RequestID: "mini-chat-save-01"}
	out := miniContractOK(t, h.bot, contractOwner, save)
	if !out.Saved || len(out.Event.Expenses) != 1 || out.Event.Expenses[0].Number <= 0 {
		t.Fatalf("chat save did not create one numbered expense: %+v", out.Event.Expenses)
	}
	expense := out.Event.Expenses[0]

	h.click(contractOwner, callback)
	save.RequestID = "mini-chat-save-02"
	miniContractError(t, h.bot, contractOwner, save, "stale")
	guest := miniContractOK(t, h.bot, permUXGuest, open).Event
	if len(guest.Expenses) != 1 {
		t.Fatalf("guest sees %d expenses after replay, want one", len(guest.Expenses))
	}
	visible := guest.Expenses[0]
	if visible.Number != expense.Number || visible.Mine || !visible.Receipt || visible.Amount != 301 || len(visible.Items) != 1 {
		t.Fatalf("guest did not receive just the saved public receipt: %+v", visible)
	}
	if line := visible.Items[0]; line.Name != "Water" || line.Amount != 301 || line.Quantity != 2 || line.Kept != 2 || len(line.Targets) != 0 {
		t.Fatalf("guest received an incorrect prorated row: %+v", line)
	}

	editDraft := miniapp.MiniInput{Action: "draft", EventID: id, Number: expense.Number}
	miniContractError(t, h.bot, permUXGuest, editDraft, "denied")
	revision := miniContractOK(t, h.bot, contractOwner, editDraft).Draft
	if revision == nil || revision.Number != expense.Number || revision.Version != expense.Version || len(revision.Lines) != 2 {
		t.Fatalf("payer did not receive the full versioned receipt: %+v", revision)
	}
	for i := range revision.Lines {
		if revision.Lines[i].Name == "Water" {
			revision.Lines[i].Targets = []int{guest.Me}
		}
	}
	edit := miniapp.MiniInput{Action: "save", EventID: id, Number: revision.Number, Version: revision.Version,
		Lines: revision.Lines, Comment: "Guest's water", Currency: "RUB", Token: revision.Token, RequestID: "mini-chat-edit-01"}
	if !miniContractOK(t, h.bot, contractOwner, edit).Saved {
		t.Fatal("receipt revision was not saved")
	}
	edit.RequestID = "mini-chat-edit-02"
	miniContractError(t, h.bot, contractOwner, edit, "stale")
	after := miniContractOK(t, h.bot, permUXGuest, open).Event
	if len(after.Expenses) != 1 {
		t.Fatalf("receipt revision left %d expenses, want one", len(after.Expenses))
	}
	revised := after.Expenses[0]
	if revised.Number != expense.Number || revised.Version <= expense.Version || revised.Comment != edit.Comment || revised.Share != 301 ||
		len(revised.Items) != 1 || !slices.Equal(revised.Items[0].Targets, []int{guest.Me}) {
		t.Fatalf("guest did not receive the targeted, revised receipt: %+v", revised)
	}
	if len(h.scan.photos) != photosBefore {
		t.Fatal("opening or saving the receipt called the photo scanner again")
	}
}

func TestMiniCreateManualInviteAndRosterStaleness(t *testing.T) {
	h := newContractHarness(t)
	create := miniapp.MiniInput{Action: "create", Title: "Mini trip", Currency: "RUB", RequestID: "mini-create-0001"}
	event := miniContractOK(t, h.bot, contractOwner, create).Event
	if event.ID == "" || event.Title != create.Title || event.Currency != "RUB" || !event.Owner || event.Token == "" {
		t.Fatalf("incorrect created event: %+v", event)
	}
	_, _ = miniContractCall(h.bot, contractOwner, create)
	if events := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{Action: "list"}).Events; len(events) != 1 || events[0].ID != event.ID {
		t.Fatalf("create replay changed the event list: %+v", events)
	}

	manual := miniapp.MiniInput{Action: "manual", EventID: event.ID, Amount: 1234, Comment: "Train", Currency: "RUB",
		RequestID: "mini-manual-0001", Token: event.Token}
	miniContractOK(t, h.bot, contractOwner, manual)
	_, _ = miniContractCall(h.bot, contractOwner, manual)

	add := miniapp.MiniInput{Action: "addMember", EventID: event.ID, Name: "Invitee"}
	if invite := miniContractOK(t, h.bot, contractOwner, add).Invite; invite == "" {
		t.Fatal("adding an unsponsored member did not return an invite")
	}
	h.update(event.ID, func(e *domain.Event) error {
		_, err := permUXLinkGuest(e)
		return err
	})
	miniContractError(t, h.bot, permUXGuest, add, "denied")
	miniContractError(t, h.bot, permUXGuest, miniapp.MiniInput{Action: "settings", EventID: event.ID, Days: event.Days}, "denied")
	manual.RequestID = "mini-manual-0002"
	miniContractError(t, h.bot, contractOwner, manual, "stale")

	out := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{Action: "open", EventID: event.ID})
	current := out.Event
	if out.Invite != "" || current.Token == "" || current.Token == event.Token {
		t.Fatal("open leaked an invite or did not refresh the changed roster token")
	}
	if len(current.Expenses) != 1 || current.Total != 1234 {
		t.Fatalf("manual replay or stale roster changed expenses: %+v", current.Expenses)
	}
	if got := current.Expenses[0]; got.Number <= 0 || got.Amount != 1234 || got.Comment != manual.Comment || !got.Mine || got.Receipt {
		t.Fatalf("incorrect manual expense: %+v", got)
	}
}

func TestReceiptHistoryEditPreservesItemTarget(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		return e.RecordDraft(contractOwner, "x", domain.ExpenseDraft{
			Amount:  300,
			Comment: "Receipt",
			Lines: []domain.ReceiptLine{{
				Item: domain.Item{Name: "Water", Amount: 300, Quantity: 3},
				Kept: 3,
				For:  "2",
			}},
		}, time.Now())
	})

	reply := h.click(contractOwner, "history:"+id)
	reply = h.click(contractOwner, savedUXButton(t, reply, "#1", true))
	if !strings.Contains(reply.text, "Morgan Guest") {
		t.Fatalf("receipt detail does not show the item target Morgan Guest: %q", reply.text)
	}
	for _, label := range []string{"Edit", "−", "Save", "Confirm"} {
		reply = h.click(contractOwner, savedUXButton(t, reply, label, true))
	}

	expenses := h.event(id).Expenses
	if len(expenses) != 1 || len(expenses[0].Lines) != 1 {
		t.Fatalf("want one expense with one receipt line, got %+v", expenses)
	}
	expense := expenses[0]
	if got := expense.Lines[0].For; got != "2" {
		t.Errorf("edited line target = %q, want %q", got, "2")
	}
	if got := expense.Amount; got != 200 {
		t.Errorf("edited expense amount = %d, want 200", got)
	}
	if got := expense.Shares[2]; got != 200 {
		t.Errorf("edited expense share for seat 2 = %d, want 200", got)
	}
}
