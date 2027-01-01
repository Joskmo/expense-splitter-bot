package chat

import "strings"

func (r request) route() error {
	if r.u.Shared != nil && r.u.Forward == nil && !r.isAdmin() {
		return nil
	}
	if allowed, err := r.admit(); !allowed || err != nil {
		return err
	}
	if r.u.CallbackID != "" {
		r.editMessageID = r.u.MessageID
	}
	if handled, err := r.adminRoute(); handled || err != nil {
		return err
	}
	if r.u.CallbackID != "" {
		return r.callback(r.u.Data)
	}
	if r.u.Data != "" {
		return nil
	}
	text := strings.TrimSpace(r.u.Text)
	if r.u.Forward == nil && strings.HasPrefix(text, "/") {
		return r.command(text)
	}
	d := r.dialog()
	if r.u.PhotoID != "" {
		if d != nil && d.step == photoStep {
			return r.scanPhoto(d)
		}
		return r.unexpectedInput(true)
	}
	if r.u.Forward != nil {
		return nil
	}
	if r.u.Text != "" && d != nil {
		switch d.step {
		case titleStep:
			if r.guest {
				r.clear()
				return r.denied()
			}
			return r.createEvent(text)
		case inviteStep, manualStep:
			return r.addPerson(d, text)
		case ttlStep:
			return r.setDays(d.eventID, text)
		case currencyStep:
			return r.setCurrency(d.eventID, text)
		case spendStep:
			return r.manualExpense(d, text)
		case receiptStep:
			return r.excludeItems(d, text)
		case receiptEditNameStep, receiptEditQuantityStep, receiptEditAmountStep:
			return r.editReceiptText(d, r.u.Text)
		case revisionAmountStep, revisionCommentStep:
			return r.revisionManualText(d, text)
		}
	}
	if r.u.Text != "" {
		return r.unexpectedInput(false)
	}
	return nil
}

func (r request) command(text string) error {
	args := strings.Fields(text)
	command, ok := r.commandForBot(args[0])
	if !ok {
		return nil
	}
	switch command {
	case "/start":
		if len(args) == 1 {
			return r.home()
		}
		r.clear()
		return r.invalidInvite(true)
	case "/cancel", "/menu":
		return r.home()
	case "/events":
		return r.events(0)
	case "/settings":
		return r.settings()
	default:
		return r.unexpectedInput(false)
	}
}

func (r request) unexpectedInput(photo bool) error {
	if notice := r.adminPendingTarget(); notice != "" {
		return r.say(notice)
	}
	if photo {
		return r.photoHelp()
	}
	return r.say(r.m.UseMenu, r.homeButton())
}

func (r request) commandForBot(word string) (string, bool) {
	command, username, addressed := strings.Cut(word, "@")
	return command, !addressed || (username != "" && strings.EqualFold(username, r.username))
}

func (r request) callback(data string) error {
	if len(data) > 64 {
		return r.stale()
	}
	switch data {
	case "home":
		return r.home()
	case "new":
		if r.guest {
			r.clear()
			return r.denied()
		}
		return r.show(&dialogue{step: titleStep}, r.m.AskTitle, r.homeButton())
	case "host_request":
		return r.requestHosting()
	case "events":
		return r.events(0)
	case "settings":
		return r.settings()
	case "lang:ru", "lang:en", "lang:auto":
		return r.setLanguage(strings.TrimPrefix(data, "lang:"))
	}
	verb, rest, _ := strings.Cut(data, ":")
	if verb == "act" {
		return r.privateAction(data)
	}
	if verb == "events" {
		if page, ok := pageNumber(rest); ok {
			return r.events(page)
		}
		return r.stale()
	}
	return r.eventAction(verb, rest)
}

func (r request) privateAction(data string) error {
	d := r.dialog()
	if d == nil {
		return r.stale()
	}
	a, ok := d.actions[data]
	if !ok {
		if d.revision != nil {
			return r.revisionExpiredAction(d.eventID, d.revision.receiptsOnly)
		}
		if d.receipt != nil && d.receipt.revision != nil {
			return r.revisionExpiredAction(d.eventID, d.receipt.revision.receiptsOnly)
		}
		return r.stale()
	}
	if a.kind >= revOpen && a.kind <= revPurgeConfirm {
		return r.revisionAction(d, a)
	}
	switch a.kind {
	case chooseSponsor, reissueInvite, askKick, confirmKick, inspectMember:
		return r.personAction(d.eventID, a)
	case saveReceipt:
		return r.confirmReceipt(d)
	case cancelReceipt:
		return r.receiptAction(d, a)
	default:
		if a.kind >= 100 {
			return r.receiptAction(d, a)
		}
		return r.stale()
	}
}
