// Package widget renders the private Telegram dashboard snapshot.
package widget

import (
	"fmt"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// Render returns the dashboard HTML for an authorized viewer's event member ID.
func Render(e *domain.Event, viewer int, m *i18n.Messages, now time.Time) (string, error) {
	var html strings.Builder
	if err := dashboardTemplate.Execute(&html, dashboardView(e, viewer, m, now)); err != nil {
		return "", err
	}
	return html.String(), nil
}

type bar struct {
	Label, Amount string
	Minor         int64
}

type transfer struct {
	Direction, Name, Amount string
}

type view struct {
	Lang, Title, Caption, Overview, Pending string
	BalanceLabel, Balance, Total            string
	Timestamp, DateTime, Empty, More        string
	Bars                                    [2]bar
	BarMax                                  int64
	Transfers                               []transfer
}

func dashboardView(e *domain.Event, viewer int, m *i18n.Messages, now time.Time) view {
	now = now.UTC()
	const transferLimit = 8
	var paid, share, total int64
	for _, x := range e.Expenses {
		if x.Deleted {
			continue
		}
		total += x.Amount
		if x.Payer == viewer {
			paid += x.Amount
		}
		share += x.Shares[viewer]
	}

	code := e.CurrencyCode()
	suffix := truncate(code, 3)
	amount := func(n int64) string { return domain.FormatMoney(n, code) + " " + suffix }
	balance := amount(paid - share)
	if paid > share {
		balance = "+" + balance
	}
	v := view{
		Lang: "en", Title: truncate(e.Title, 64), Caption: "Private snapshot",
		Overview: "Overview", Pending: "Pending transfers",
		BalanceLabel: m.Balance, Balance: balance, Total: fmt.Sprintf(m.TotalSpent, amount(total)),
		Timestamp: now.Format("2006-01-02 15:04:05 UTC"), DateTime: now.Format(time.RFC3339),
		Empty: "You have no pending transfers.",
		Bars: [2]bar{
			{Label: "You paid", Amount: amount(paid), Minor: paid},
			{Label: "Your share", Amount: amount(share), Minor: share},
		},
		BarMax: max(1, paid, share),
	}
	send, receive, more := "Pay to", "Receive from", "%d more in the bot"
	if m == &i18n.RU {
		v.Lang, v.Caption = "ru", "Личный снимок"
		v.Overview, v.Pending = "Сводка", "Предстоящие переводы"
		v.Empty = "У вас нет предстоящих переводов."
		v.Bars[0].Label, v.Bars[1].Label = "Вы оплатили", "Ваша доля"
		send, receive, more = "Кому перевести", "От кого получить", "Ещё в боте: %d"
	}

	omitted := 0
	if paid != share {
		for _, t := range e.Transfers() {
			var other int
			var direction string
			switch viewer {
			case t.From:
				other, direction = t.To, send
			case t.To:
				other, direction = t.From, receive
			default:
				continue
			}
			if len(v.Transfers) == transferLimit {
				omitted++
				continue
			}
			v.Transfers = append(v.Transfers, transfer{
				Direction: direction, Name: truncate(memberName(e, other), 48), Amount: amount(t.Amount),
			})
		}
	}
	if omitted != 0 {
		v.More = fmt.Sprintf(more, omitted)
	}
	return v
}

func memberName(e *domain.Event, id int) string {
	if id < 1 || id > len(e.Members) || e.Members[id-1].ID != id {
		return ""
	}
	return e.Members[id-1].Name
}

func truncate(s string, limit int) string {
	for i := range s {
		if limit == 0 {
			return s[:i] + "…"
		}
		limit--
	}
	return s
}
