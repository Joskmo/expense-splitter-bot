package chat

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) eventView(e *domain.Event, prefix string) error {
	text, rows := r.eventCard(e, prefix)
	if text == "" {
		return r.denied()
	}
	if r.miniURL != "" {
		r.card = miniCard{eventID: e.ID}
	}
	return r.show(nil, text, rows...)
}

func (r request) eventCard(e *domain.Event, prefix string) (string, [][]telegram.Button) {
	viewer, ok := e.MemberFor(r.u.UserID)
	if !ok {
		return "", nil
	}
	active := 0
	for _, m := range e.Members {
		if m.Active {
			active++
		}
	}
	var total, paid, share int64
	hasLiveExpenses := false
	for _, x := range e.Expenses {
		if x.Deleted {
			continue
		}
		hasLiveExpenses = true
		total += x.Amount
		if x.Payer == viewer.ID {
			paid += x.Amount
		}
		// Stored shares already include any guests the viewer sponsored at the time.
		share += x.Shares[viewer.ID]
	}
	code := e.CurrencyCode()
	amount := func(minor int64) string { return domain.FormatMoney(minor, code) + " " + code }
	var text strings.Builder
	if prefix != "" {
		fmt.Fprintf(&text, "%s\n\n", prefix)
	}
	fmt.Fprintf(&text, "%s\n", line(e.Title))
	fmt.Fprintf(&text, r.m.ActiveParticipants, active)
	fmt.Fprintf(&text, " · "+r.m.EventCurrency+"\n\n", code)
	if !hasLiveExpenses {
		text.WriteString(r.m.NoExpenses)
	} else {
		switch net := paid - share; {
		case net > 0:
			fmt.Fprintf(&text, r.m.ViewerIsOwed, amount(net))
		case net < 0:
			fmt.Fprintf(&text, r.m.ViewerOwes, amount(-net))
		default:
			text.WriteString(r.m.ViewerSettled)
		}
		fmt.Fprintf(&text, "\n\n"+r.m.TotalSpent, amount(total))
		if paid != 0 {
			fmt.Fprintf(&text, "\n"+r.m.ViewerPaid, amount(paid))
		}
		if share != 0 {
			fmt.Fprintf(&text, "\n"+r.m.ViewerShare, amount(share))
		}
	}

	id := e.ID
	var rows [][]telegram.Button
	if e.Owner == r.u.UserID && !hasLiveExpenses && active == 1 {
		fmt.Fprintf(&text, "\n\n%s", r.m.InviteHint)
		rows = append(rows, eventButton("🔗 "+r.m.Invite, "invite", id))
	}
	spend := eventControl("➕ "+r.m.ShortExpense, "spend", id)
	scan := eventControl("📷 "+r.m.Scan, "scan", id)
	spend.Style, scan.Style = "primary", "primary"
	eventLink := telegram.Button{Text: "📂 " + r.m.Events, Data: "events"}
	if mini := r.miniButton(url.Values{"event": {id}}); len(mini) != 0 {
		eventLink = mini[0]
		eventLink.Style = ""
	}
	rows = append(rows,
		[]telegram.Button{spend, scan},
		[]telegram.Button{eventControl("⚖️ "+r.m.Balance, "balance", id), eventControl("🧾 "+r.m.ShortHistory, "history", id)},
		[]telegram.Button{eventLink, eventControl(r.revisionText("More", "Ещё"), "more", id)},
	)
	return text.String(), rows
}

func (r request) eventMore(e *domain.Event) error {
	id := e.ID
	people := eventButton("👥 "+r.m.ShortPeople, "people", id)
	if !r.guest && e.Owner == r.u.UserID {
		people = append(people, eventControl("⚙ "+r.m.Settings, "manage", id))
	}
	rows := [][]telegram.Button{people}
	if r.miniURL != "" {
		rows = append(rows, eventButton(r.revisionText("📊 Snapshot", "📊 Сводка"), "widget", id))
	}
	back := eventControl(r.revisionText("← Back to event", "← К событию"), "open", id)
	back.Style = "primary"
	rows = append(rows, []telegram.Button{
		{Text: "📂 " + r.m.Events, Data: "events"},
		{Text: "🏠 " + r.m.HomeLabel, Data: "home"},
	}, []telegram.Button{back})
	text := line(e.Title) + " · " + r.revisionText("More", "Ещё")
	return r.show(nil, text, rows...)
}

func (r request) eventSettings(e *domain.Event) error {
	linkLifetime := r.m.LinkDays
	if e.Days == 1 {
		linkLifetime = r.m.LinkDay
	}
	text := fmt.Sprintf("%s\n%s\n\n%s\n%s", r.m.EventSettings, line(e.Title),
		fmt.Sprintf(r.m.EventCurrency, e.CurrencyCode()), fmt.Sprintf(linkLifetime, e.Days))
	rows := [][]telegram.Button{eventButton(r.m.Ttl, "ttl", e.ID)}
	if len(e.Expenses) == 0 {
		rows = append(rows, eventButton(r.m.ChangeCurrency, "currency", e.ID))
	} else {
		text += "\n\n" + r.m.CurrencyLocked
	}
	return r.show(nil, text, append(rows, r.backButton(e.ID))...)
}
