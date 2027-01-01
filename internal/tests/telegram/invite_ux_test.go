package telegram_test

import (
	"strings"
	"testing"
)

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
