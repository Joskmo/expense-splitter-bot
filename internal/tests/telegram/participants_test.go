package telegram_test

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestPeopleUXOrganizerListGroupsSetupBeforeMemberDetails(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const pending, sponsored = "Dani Reed", "Sage Park"
	owner := peopleUXMember(t, h.event(id), "Quinn Owner")
	h.update(id, func(e *domain.Event) error {
		if _, err := e.Add(contractOwner, pending, 0); err != nil {
			return err
		}
		_, err := e.Add(contractOwner, sponsored, owner.ID)
		return err
	})

	list := h.click(contractOwner, "people:"+id)
	e := h.event(id)
	peopleUXStatus(t, list, owner, "active", "organizer", "owner", "creator", "joined", "✅", "✓", "✔", "👑", "🟢")
	peopleUXStatus(t, list, peopleUXMember(t, e, pending), "pending", "invit", "wait", "not joined", "⏳", "⌛")
	peopleUXStatus(t, list, peopleUXMember(t, e, sponsored), "sponsor", "guest", "covered", "paid by", "Quinn Owner", "→", "↳")

	invite := list.button(t, "invite:"+id)
	add := list.labeled(t, "add", "without telegram", "no telegram", "guest", "offline")
	if invite.Data == add.Data {
		t.Fatal("inviting and adding without Telegram must be separate actions")
	}
	seen := make(map[string]bool)
	for _, button := range list.buttons {
		seen[button.Data] = true
		if (strings.Contains(button.Text, pending) || strings.Contains(button.Text, sponsored)) &&
			(!seen[invite.Data] || !seen[add.Data]) {
			t.Errorf("member button %q appears before the organizer's setup actions", button.Text)
		}
	}
	list.labeled(t, pending)
	list.labeled(t, sponsored)
	peopleUXNoButtons(t, list, "remove", "kick", "delete", "reissue")

	ruList := h.step(telegram.Update{UserID: contractOwner, Language: "ru", Data: "people:" + id})
	ruList.contains(t, pending, sponsored)
	ruList.labeled(t, "приглас", "приглаш")
	peopleUXNoButtons(t, ruList, "удал", "исключ", "выгнать")
}

func TestPeopleUXRemovalRequiresFreshConfirmation(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const target, other = "Dani Reed", "Nora Hall"
	h.update(id, func(e *domain.Event) error {
		if _, err := e.Add(contractOwner, target, 0); err != nil {
			return err
		}
		_, err := e.Add(contractOwner, other, 0)
		return err
	})

	openDetail := func(list contractReply) contractReply {
		t.Helper()
		detail := h.click(contractOwner, list.labeled(t, target).Data)
		detail.contains(t, target)
		return detail
	}
	openConfirm := func(detail contractReply) (contractReply, telegram.Button) {
		t.Helper()
		remove := detail.labeled(t, "remove", "kick", "delete")
		warning := h.click(contractOwner, remove.Data)
		warning.contains(t, target)
		if !peopleUXHasCue(warning.text, "remove", "kick", "delete", "sure", "⚠") {
			t.Errorf("the confirmation did not warn about removal: %q", warning.text)
		}
		confirm := warning.labeled(t, "confirm", "remove", "kick", "delete", "yes", "✓", "✅")
		if confirm.Data == remove.Data {
			t.Fatal("removing from the detail and confirming must be separate actions")
		}
		peopleUXMember(t, h.event(id), target)
		return warning, confirm
	}

	detail := openDetail(h.click(contractOwner, "people:"+id))
	detail.labeled(t, "reissue")
	list := h.click(contractOwner, detail.labeled(t, "back", "people", "participants", "←", "↩").Data)
	list.contains(t, target, other)
	warning, stale := openConfirm(openDetail(list))
	cancel := warning.labeled(t, "cancel", "back", "people", "participants", "←", "↩")
	h.click(contractOwner, cancel.Data)
	h.click(contractOwner, stale.Data)
	peopleUXMember(t, h.event(id), target)

	_, confirm := openConfirm(openDetail(h.click(contractOwner, "people:"+id)))
	if confirm.Data == stale.Data {
		t.Fatal("a fresh removal confirmation reused the cancelled callback")
	}
	h.click(contractOwner, confirm.Data)
	e := h.event(id)
	if member := peopleUXRetainedMember(t, e, target); member.Active {
		t.Fatalf("confirmed removal left %q active in the event", target)
	}
	peopleUXMember(t, e, other)
	peopleUXMember(t, e, "Quinn Owner")
}

func TestPeopleUXNonownerCannotUseOwnerRemoval(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const joiner int64 = 98510
	const target = "Dani Reed"
	h.click(contractOwner, "invite:"+id)
	start := len(h.wire.sent)
	h.text(contractOwner, "Nora Hall")
	var payload string
	for _, msg := range h.wire.sent[start:] {
		if match := peopleUXStartLink.FindStringSubmatch(msg.text); msg.uid == contractOwner && len(match) > 0 {
			payload = match[1]
			break
		}
	}
	if payload == "" {
		t.Fatal("owner did not receive an invite for the nonowner fixture")
	}
	h.text(joiner, "/start "+payload)
	var active domain.Member
	for _, member := range h.event(id).Members {
		if member.UserID == joiner {
			active = member
			break
		}
	}
	if active.UserID != joiner {
		t.Fatal("invite recipient did not join the event")
	}
	h.update(id, func(e *domain.Event) error {
		_, err := e.Add(contractOwner, target, 0)
		return err
	})

	list := h.click(joiner, "people:"+id)
	list.contains(t, "Quinn Owner", target)
	peopleUXStatus(t, list, active, "active", "joined", "connected", "telegram", "✅", "✓", "✔", "🟢")
	peopleUXNoButtons(t, list, "invite", "add", "reissue", "remove", "kick", "delete", target, active.Name, "Quinn Owner")
	ownerList := h.click(contractOwner, "people:"+id)
	detail := h.click(contractOwner, ownerList.labeled(t, target).Data)
	warning := h.click(contractOwner, detail.labeled(t, "remove", "kick", "delete").Data)
	confirm := warning.labeled(t, "confirm", "remove", "kick", "delete", "yes", "✓", "✅")
	h.click(joiner, confirm.Data)
	peopleUXMember(t, h.event(id), target)
}

func TestPeopleUXInviteAnotherStartsAnotherInvite(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	wire := &peopleUXInviteWire{contractWire: &h.wire, forward: h.wire.Send}
	h.bot = newTestBot(h.db, wire, &h.scan, contractUsername)

	checkInvite := func(name string) string {
		t.Helper()
		before := len(wire.invites)
		h.text(contractOwner, name)
		if len(wire.invites) == before {
			t.Fatalf("no invitation link sent for %q", name)
		}
		invite := wire.invites[before]
		invite.contains(t, name, "Weekend Picnic")
		return peopleUXStartLink.FindStringSubmatch(invite.text)[1]
	}

	h.click(contractOwner, "invite:"+id)
	first := checkInvite("Dani Reed")
	invite := wire.invites[0]
	another := invite.button(t, "invite:"+id)
	label := strings.ToLower(another.Text)
	if !strings.Contains(label, "invite") || !strings.Contains(label, "another") {
		t.Errorf("repeat-invite button does not advertise another invite: %q", another.Text)
	}
	people := invite.button(t, "people:"+id)
	back := invite.labeled(t, "back", "←", "↩")
	if back.Data == people.Data || back.Data == another.Data {
		t.Fatal("the invitation should offer a separate back action")
	}

	h.click(contractOwner, another.Data)
	if second := checkInvite("Sage Park"); second == first {
		t.Fatal("inviting another person reused the first person's link")
	}
	e := h.event(id)
	peopleUXMember(t, e, "Dani Reed")
	peopleUXMember(t, e, "Sage Park")
}

var peopleUXStartLink = regexp.MustCompile(regexp.QuoteMeta("https://t.me/"+contractUsername+"?start=") + `([A-Za-z0-9_-]+)`)

type peopleUXInviteWire struct {
	*contractWire
	forward func(context.Context, int64, string, [][]telegram.Button) error
	invites []contractReply
}

func (w *peopleUXInviteWire) Send(ctx context.Context, uid int64, text string, rows [][]telegram.Button) error {
	if uid == contractOwner && peopleUXStartLink.MatchString(text) {
		reply := contractReply{text: text}
		for _, row := range rows {
			reply.buttons = append(reply.buttons, row...)
		}
		w.invites = append(w.invites, reply)
	}
	return w.forward(ctx, uid, text, rows)
}

func peopleUXMember(t *testing.T, event *domain.Event, name string) domain.Member {
	t.Helper()
	member := peopleUXRetainedMember(t, event, name)
	if !member.Active {
		t.Fatalf("participant %q is inactive", name)
	}
	return member
}

func peopleUXRetainedMember(t *testing.T, event *domain.Event, name string) domain.Member {
	t.Helper()
	for _, member := range event.Members {
		if member.Name == name {
			return member
		}
	}
	t.Fatalf("event is missing participant %q", name)
	return domain.Member{}
}

func peopleUXStatus(t *testing.T, list contractReply, member domain.Member, cues ...string) {
	t.Helper()
	index := regexp.MustCompile(`\b` + strconv.Itoa(member.ID) + `\b`)
	for _, line := range strings.Split(list.text, "\n") {
		if !strings.Contains(line, member.Name) || !index.MatchString(line) {
			continue
		}
		if peopleUXHasCue(strings.ReplaceAll(line, member.Name, ""), cues...) {
			return
		}
	}
	t.Errorf("no indexed participant line for %q with status %v in %q", member.Name, cues, list.text)
}

func peopleUXNoButtons(t *testing.T, reply contractReply, cues ...string) {
	t.Helper()
	for _, button := range reply.buttons {
		if peopleUXHasCue(button.Text, cues...) {
			t.Errorf("unexpected action %q (%s)", button.Text, button.Data)
		}
	}
}

func peopleUXHasCue(text string, cues ...string) bool {
	text = strings.ToLower(text)
	for _, cue := range cues {
		if strings.Contains(text, strings.ToLower(cue)) {
			return true
		}
	}
	return false
}

func TestOwnerInviteLinkIdentifiesEventAndParticipant(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const name = "Ли Иванова"

	checkLink := func(action string, send func()) {
		t.Helper()
		start := len(h.wire.sent)
		send()
		for _, msg := range h.wire.sent[start:] {
			if msg.uid == contractOwner && strings.Contains(msg.text, "https://t.me/"+contractUsername+"?start=") {
				for _, want := range []string{"Weekend Picnic", name} {
					if !strings.Contains(msg.text, want) {
						t.Errorf("%s: invitation %q is missing %q", action, msg.text, want)
					}
				}
				return
			}
		}
		t.Errorf("%s: no invitation link sent to the owner", action)
	}

	h.click(contractOwner, "invite:"+id)
	checkLink("create", func() { h.text(contractOwner, name) })
	person := h.click(contractOwner, "people:"+id).labeled(t, name)
	reissue := h.click(contractOwner, person.Data).labeled(t, "reissue")
	checkLink("reissue", func() { h.click(contractOwner, reissue.Data) })
}
