package app

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func (r request) home() error {
	r.clear()
	events, err := r.visibleEvents()
	if err != nil {
		return r.storageError()
	}
	intro := r.m.home
	eventText := r.m.recentEvents
	if len(events) == 0 {
		eventText = r.m.homeEmpty
	}
	rows := make([][]telegram.Button, 0, 5)
	for _, e := range events[:min(3, len(events))] {
		rows = append(rows, eventButton(line(e.Title), "open", e.ID))
	}
	eventsButton := telegram.Button{Text: "📂 " + r.m.events, Data: "events"}
	settingsButton := telegram.Button{Text: "⚙️ " + r.m.settings, Data: "settings"}
	if r.guest {
		status, hostButton := r.guestHome()
		intro += "\n\n" + status
		if len(events) == 0 {
			eventText = r.m.noEvents
		}
		if len(hostButton) > 0 {
			rows = append(rows, hostButton)
		}
		rows = append(rows, []telegram.Button{eventsButton, settingsButton})
	} else {
		rows = append(rows, []telegram.Button{
			{Text: "➕ " + r.m.newEvent, Data: "new", Style: "primary"},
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

func (r request) homeButton() []telegram.Button { return button(r.m.homeLabel, "home") }

func (r request) settings() error {
	return r.show(nil, r.m.languagePrompt, []telegram.Button{
		{Text: r.m.russian, Data: "lang:ru"},
		{Text: r.m.english, Data: "lang:en"},
		{Text: r.m.auto, Data: "lang:auto"},
	}, r.homeButton())
}

func (r request) setLanguage(lang string) error {
	if lang == "auto" {
		lang = ""
	}
	if err := r.repo.SetLanguage(r.ctx, r.u.UserID, lang); err != nil {
		return r.storageError()
	}
	r.m = localized(lang, r.u.Language)
	return r.home()
}

func (r request) createEvent(title string) error {
	if r.guest {
		r.clear()
		return r.denied()
	}
	name := strings.TrimSpace(r.u.Name)
	if name == "" {
		name = r.m.owner
	}
	if runes := []rune(name); len(runes) > 48 {
		name = strings.TrimSpace(string(runes[:48]))
	}
	e, err := domain.NewEvent(rand.Text(), title, r.u.UserID, name)
	if err != nil {
		return r.say(r.m.askTitle, r.homeButton())
	}
	if err := e.SetCurrency(r.u.UserID, domain.CurrencyForLanguage(r.u.Language)); err != nil {
		return r.storageError()
	}
	if err := r.repo.Create(r.ctx, e); err != nil {
		return r.storageError()
	}
	return r.eventView(e, "")
}

func (r request) visibleEvents() ([]domain.Event, error) {
	events, err := r.repo.List(r.ctx, r.u.UserID)
	if err != nil || !r.guest {
		return events, err
	}
	var visible []domain.Event
	for _, event := range events {
		if r.allowsEvent(event.ID) {
			visible = append(visible, event)
		}
	}
	return visible, nil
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
	text := r.m.events
	if len(events) == 0 {
		text = r.m.noEvents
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
	e := r.loadEvent(id, owner)
	if e == nil {
		return r.denied()
	}
	switch verb {
	case "open":
		return r.eventView(e, "")
	case "more":
		return r.eventMore(e)
	case "widget":
		return r.sendMiniWidget(e)
	case "invite":
		return r.prompt(inviteStep, id, r.m.askInvite)
	case "manual":
		return r.sponsors(e, page)
	case "people":
		return r.people(e, page)
	case "manage":
		return r.eventSettings(e)
	case "ttl":
		return r.prompt(ttlStep, id, fmt.Sprintf(r.m.askTTL, e.Days))
	case "currency":
		if len(e.Expenses) != 0 {
			return r.show(nil, r.m.currencyLocked, r.backButton(id))
		}
		return r.prompt(currencyStep, id, fmt.Sprintf(r.m.askCurrency, e.CurrencyCode()))
	case "spend":
		code := e.CurrencyCode()
		return r.show(&dialogue{step: spendStep, eventID: id, currency: code}, r.spendPrompt(code), r.backButton(id))
	case "scan":
		code := e.CurrencyCode()
		return r.show(&dialogue{step: photoStep, eventID: id, currency: code}, fmt.Sprintf(r.m.askPhoto, code),
			eventButton(r.m.spend, "spend", id), eventButton(r.m.receiptPrivacy, "privacy", id), r.backButton(id))
	case "privacy":
		return r.show(nil, r.m.receiptPrivacy+"\n\n"+fmt.Sprintf(r.m.photoDisclosure, e.CurrencyCode()),
			eventButton(r.m.backToScan, "scan", id))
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

func (r request) backButton(id string) []telegram.Button { return eventButton(r.m.back, "open", id) }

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
		nav = append(nav, telegram.Button{Text: r.m.prev, Data: prefix + ":" + strconv.Itoa(page-1)})
	}
	if page < max(0, count-1)/pageSize {
		nav = append(nav, telegram.Button{Text: r.m.next, Data: prefix + ":" + strconv.Itoa(page+1)})
	}
	if len(nav) != 0 {
		rows = append(rows, nav)
	}
	return rows
}

func line(text string) string { return strings.Join(strings.Fields(text), " ") }
