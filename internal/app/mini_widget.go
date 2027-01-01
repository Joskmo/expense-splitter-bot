package app

import (
	"context"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type widgetSender interface {
	Widget(context.Context, int64, string) error
}

// sendMiniWidget handles the dashboard's snapshot action. Keep eventView as
// the plain-message fallback; opening the event itself needn't send a widget.
func (r request) sendMiniWidget(e *domain.Event) error {
	if r.u.UserID <= 0 {
		return errDenied
	}
	if e == nil || !r.allowsEvent(e.ID) {
		return r.denied()
	}
	viewer, active := e.MemberFor(r.u.UserID)
	if !active {
		return r.denied()
	}
	sender, supported := r.tg.(widgetSender)
	if r.miniURL == "" || !supported {
		return r.eventView(e, "")
	}

	var html strings.Builder
	data := r.miniWidgetData(e, viewer.ID, time.Now().UTC())
	if err := miniWidgetTemplate.Execute(&html, data); err == nil {
		if err := sender.Widget(r.ctx, r.u.UserID, html.String()); err == nil {
			r.clear()
			return nil
		}
	}
	return r.eventView(e, "")
}

type miniWidgetBar struct {
	Label, Amount string
	Minor         int64
}

type miniWidgetTransfer struct {
	Direction, Name, Amount string
}

type miniWidgetView struct {
	Lang, Title, Caption, Overview, Pending string
	BalanceLabel, Balance, Total            string
	Timestamp, DateTime, Empty, More        string
	Bars                                    [2]miniWidgetBar
	BarMax                                  int64
	Transfers                               []miniWidgetTransfer
}

func (r request) miniWidgetData(e *domain.Event, viewer int, now time.Time) miniWidgetView {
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
	suffix := miniWidgetText(code, 3)
	amount := func(n int64) string { return domain.FormatMoney(n, code) + " " + suffix }
	balance := amount(paid - share)
	if paid > share {
		balance = "+" + balance
	}
	v := miniWidgetView{
		Lang: "en", Title: miniWidgetText(e.Title, 64), Caption: "Private snapshot",
		Overview: "Overview", Pending: "Pending transfers",
		BalanceLabel: r.m.balance, Balance: balance, Total: fmt.Sprintf(r.m.totalSpent, amount(total)),
		Timestamp: now.Format("2006-01-02 15:04:05 UTC"), DateTime: now.Format(time.RFC3339),
		Empty: "You have no pending transfers.",
		Bars: [2]miniWidgetBar{
			{Label: "You paid", Amount: amount(paid), Minor: paid},
			{Label: "Your share", Amount: amount(share), Minor: share},
		},
		BarMax: max(1, paid, share),
	}
	send, receive, more := "Pay to", "Receive from", "%d more in the bot"
	if r.m == &ru {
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
			m, _ := member(e, other)
			v.Transfers = append(v.Transfers, miniWidgetTransfer{
				Direction: direction, Name: miniWidgetText(m.Name, 48), Amount: amount(t.Amount),
			})
		}
	}
	if omitted != 0 {
		v.More = fmt.Sprintf(more, omitted)
	}
	return v
}

func miniWidgetText(s string, limit int) string {
	for i := range s {
		if limit == 0 {
			return s[:i] + "…"
		}
		limit--
	}
	return s
}

var miniWidgetTemplate = template.Must(template.New("mini widget").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
:root{color-scheme:light dark;--bg:#edf7f6;--card:#fff;--ink:#152e30;--muted:#496466;--line:#cfe2df;--teal:#007c72;--share:#44838a}
@media(prefers-color-scheme:dark){:root{--bg:#102426;--card:#183134;--ink:#edf9f7;--muted:#acc9c8;--line:#35575a;--teal:#59d7c6;--share:#87b9bd}}
*{box-sizing:border-box}[hidden]{display:none!important}
body{margin:0;padding:14px;background:var(--bg);color:var(--ink);font:14px/1.45 system-ui,sans-serif}
main{max-width:38rem;margin:auto;padding:16px;background:var(--card);border:1px solid var(--line);border-radius:16px;overflow-wrap:anywhere}
h1{font-size:1.35rem;line-height:1.2;margin:.2rem 0 1rem}p{margin:.5rem 0}small,footer{color:var(--muted)}
nav{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:12px}button{font:inherit;color:var(--ink);background:var(--card);border:1px solid var(--line);border-radius:100px;padding:5px 12px;cursor:pointer}
button[aria-pressed=true]{color:var(--teal);border-color:var(--teal);font-weight:650}button:focus-visible{outline:2px solid var(--teal);outline-offset:2px}
.hero{padding:9px 12px;border-left:3px solid var(--teal);border-radius:5px;background:var(--bg)}
.hero strong{display:block;color:var(--teal);font-size:1.35rem;font-variant-numeric:tabular-nums}
.row{display:flex;justify-content:space-between;align-items:baseline;gap:8px;flex-wrap:wrap}
progress{display:block;width:100%;height:7px;margin:2px 0 8px;accent-color:var(--teal)}progress.share{accent-color:var(--share)}
ul{list-style:none;padding:0;margin:0}li{padding:6px 0;border-bottom:1px solid var(--line)}
footer{margin-top:12px;font-size:.8rem}
</style>
</head>
<body><main>
<small>{{.Caption}}</small>
<h1><bdi>{{.Title}}</bdi></h1>
<nav id="toggle" hidden>
<button type="button" aria-controls="overview" aria-pressed="true">{{.Overview}}</button>
<button type="button" aria-controls="pending" aria-pressed="false">{{.Pending}}</button>
</nav>
<section id="overview" aria-label="{{.Overview}}">
<p class="hero"><small>{{.BalanceLabel}}</small><strong>{{.Balance}}</strong></p>
<p>{{.Total}}</p>
{{range $i, $bar := .Bars}}
<div class="row"><span>{{$bar.Label}}</span><strong>{{$bar.Amount}}</strong></div>
<progress{{if $i}} class="share"{{end}} aria-label="{{$bar.Label}}" value="{{$bar.Minor}}" max="{{$.BarMax}}"></progress>
{{end}}
</section>
<section id="pending" aria-label="{{.Pending}}">
{{if .Transfers}}<ul>{{range .Transfers}}
<li class="row"><span><small>{{.Direction}}</small> <bdi>{{.Name}}</bdi></span><strong>{{.Amount}}</strong></li>
{{end}}</ul>{{else}}<p>{{.Empty}}</p>{{end}}
{{if .More}}<p><small>{{.More}}</small></p>{{end}}
</section>
<footer><time datetime="{{.DateTime}}">{{.Timestamp}}</time></footer>
</main>
<script>
const toggle = document.getElementById('toggle');
const buttons = toggle.querySelectorAll('button');
function selectPanel(selected) {
  for (const button of buttons) {
    const active = button === selected;
    button.setAttribute('aria-pressed', String(active));
    document.getElementById(button.getAttribute('aria-controls')).hidden = !active;
  }
}
for (const button of buttons) button.addEventListener('click', () => selectPanel(button));
selectPanel(buttons[0]);
toggle.hidden = false;
</script>
</body></html>`))
