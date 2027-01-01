package chat

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) home() error {
	r.clear()
	events, err := r.visibleEvents()
	if err != nil {
		return r.storageError()
	}
	intro := r.m.Home
	eventText := r.m.RecentEvents
	if len(events) == 0 {
		eventText = r.m.HomeEmpty
	}
	rows := make([][]telegram.Button, 0, 5)
	for _, e := range events[:min(3, len(events))] {
		rows = append(rows, eventButton(line(e.Title), "open", e.ID))
	}
	eventsButton := telegram.Button{Text: "📂 " + r.m.Events, Data: "events"}
	settingsButton := telegram.Button{Text: "⚙️ " + r.m.Settings, Data: "settings"}
	if r.guest {
		status, hostButton := r.guestHome()
		intro += "\n\n" + status
		if len(events) == 0 {
			eventText = r.m.NoEvents
		}
		if len(hostButton) > 0 {
			rows = append(rows, hostButton)
		}
		rows = append(rows, []telegram.Button{eventsButton, settingsButton})
	} else {
		rows = append(rows, []telegram.Button{
			{Text: "➕ " + r.m.NewEvent, Data: "new", Style: "primary"},
			eventsButton,
		})
		settings := []telegram.Button{settingsButton}
		if r.isAdmin() {
			label := r.revisionText("Admin", "Администрирование")
			settings = append(settings, telegram.Button{Text: label, Data: "admin"})
		}
		rows = append(rows, settings)
	}
	if mini := r.miniButton(nil); len(mini) != 0 {
		mini[0].Style = ""
		rows = append(rows, mini)
	}
	return r.show(nil, intro+"\n\n"+eventText, rows...)
}

func (r request) homeButton() []telegram.Button { return button(r.m.HomeLabel, "home") }

func (r request) settings() error {
	return r.show(nil, r.m.LanguagePrompt, []telegram.Button{
		{Text: r.m.Russian, Data: "lang:ru"},
		{Text: r.m.English, Data: "lang:en"},
		{Text: r.m.Auto, Data: "lang:auto"},
	}, r.homeButton())
}

func (r request) setLanguage(lang string) error {
	if lang == "auto" {
		lang = ""
	}
	if err := r.repo.SetLanguage(r.ctx, r.u.UserID, lang); err != nil {
		return r.storageError()
	}
	r.m = i18n.Localized(lang, r.u.Language)
	return r.home()
}

func (r request) createEvent(title string) error {
	defaultCode := domain.CurrencyForLanguage(r.u.Language)
	e, err := r.actor().Create(r.ctx, r.repo, application.EventSpec{
		ID:           rand.Text(),
		Title:        title,
		FallbackName: r.m.Owner,
		Currency:     defaultCode,
	})
	switch {
	case errors.Is(err, application.ErrDenied):
		r.clear()
		return r.denied()
	case errors.Is(err, application.ErrInvalid):
		return r.say(r.m.AskTitle, r.homeButton())
	case err != nil:
		return r.storageError()
	}
	return r.eventView(e, "")
}

func (r request) visibleEvents() ([]domain.Event, error) {
	return r.actor().VisibleEvents(r.ctx, r.repo)
}

func (r request) events(page int) error {
	events, err := r.visibleEvents()
	if err != nil {
		return r.storageError()
	}
	from, to, ok := pageBounds(len(events), page)
	if !ok {
		return r.stale()
	}
	text := r.m.Events
	if len(events) == 0 {
		text = r.m.NoEvents
	}
	var rows [][]telegram.Button
	for _, e := range events[from:to] {
		rows = append(rows, eventButton(line(e.Title), "open", e.ID))
	}
	rows = r.paginate(rows, "events", page, len(events))
	return r.show(nil, text, append(rows, r.homeButton())...)
}

func (r request) eventAction(verb, data string) error {
	var owner bool
	switch verb {
	case "invite", "manual", "manage", "ttl", "currency", "receipts":
		owner = true
	case "open", "more", "people", "spend", "scan", "privacy", "balance", "history", "widget":
	default:
		return r.stale()
	}
	id, suffix, paged := strings.Cut(data, ":")
	if id == "" {
		return r.stale()
	}
	page := 0
	if paged {
		var ok bool
		page, ok = pageNumber(suffix)
		if !ok || (verb != "people" && verb != "manual" && verb != "history" && verb != "receipts") {
			return r.stale()
		}
	}
	e, err := r.openEvent(id, owner)
	if err != nil {
		return r.openFailure(err)
	}
	switch verb {
	case "open":
		return r.eventView(e, "")
	case "more":
		return r.eventMore(e)
	case "widget":
		return r.sendMiniWidget(e)
	case "invite":
		return r.prompt(inviteStep, id, r.m.AskInvite)
	case "manual":
		return r.sponsors(e, page)
	case "people":
		return r.people(e, page)
	case "manage":
		return r.eventSettings(e)
	case "ttl":
		return r.prompt(ttlStep, id, fmt.Sprintf(r.m.AskTTL, e.Days))
	case "currency":
		if len(e.Expenses) != 0 {
			return r.show(nil, r.m.CurrencyLocked, r.backButton(id))
		}
		return r.prompt(currencyStep, id, fmt.Sprintf(r.m.AskCurrency, e.CurrencyCode()))
	case "spend":
		code := e.CurrencyCode()
		return r.show(&dialogue{step: spendStep, eventID: id, currency: code}, r.spendPrompt(code), r.backButton(id))
	case "scan":
		code := e.CurrencyCode()
		return r.show(&dialogue{step: photoStep, eventID: id, currency: code}, fmt.Sprintf(r.m.AskPhoto, code),
			eventButton(r.m.Spend, "spend", id), eventButton(r.m.ReceiptPrivacy, "privacy", id), r.backButton(id))
	case "privacy":
		return r.show(nil, r.m.ReceiptPrivacy+"\n\n"+fmt.Sprintf(r.m.PhotoDisclosure, e.CurrencyCode()),
			eventButton(r.m.BackToScan, "scan", id))
	case "balance":
		return r.balance(e)
	case "history":
		return r.historyPage(e, page)
	case "receipts":
		return r.historyList(e, page, true, "")
	}
	return r.stale()
}

func (r request) prompt(s step, id, text string) error {
	return r.show(&dialogue{step: s, eventID: id}, text, r.backButton(id))
}

func eventControl(label, verb, id string) telegram.Button {
	return telegram.Button{Text: label, Data: verb + ":" + id}
}

func eventButton(label, verb, id string) []telegram.Button {
	return []telegram.Button{eventControl(label, verb, id)}
}

func (r request) backButton(id string) []telegram.Button { return eventButton(r.m.Back, "open", id) }

const pageSize = 8

func pageNumber(text string) (int, bool) {
	n, err := strconv.Atoi(text)
	return n, err == nil && n >= 0 && strconv.Itoa(n) == text
}

func pageBounds(count, page int) (from, to int, ok bool) {
	if page < 0 || page > max(0, count-1)/pageSize {
		return 0, 0, false
	}
	from = page * pageSize
	return from, from + min(pageSize, count-from), true
}

func (r request) paginate(rows [][]telegram.Button, prefix string, page, count int) [][]telegram.Button {
	var nav []telegram.Button
	if page > 0 {
		nav = append(nav, telegram.Button{Text: r.m.Prev, Data: prefix + ":" + strconv.Itoa(page-1)})
	}
	if page < max(0, count-1)/pageSize {
		nav = append(nav, telegram.Button{Text: r.m.Next, Data: prefix + ":" + strconv.Itoa(page+1)})
	}
	if len(nav) != 0 {
		rows = append(rows, nav)
	}
	return rows
}

func line(text string) string { return strings.Join(strings.Fields(text), " ") }
