package telegram_test

import "testing"

func TestCompactEventMenu(t *testing.T) {
	for _, tc := range []struct {
		name string
		mini bool
	}{
		{name: "with Mini App", mini: true},
		{name: "without Mini App"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			if tc.mini {
				miniLinksEnable(t, h.bot)
			}

			assertNoMini := func(reply contractReply) {
				t.Helper()
				for _, button := range reply.buttons {
					if button.WebApp != nil || button.Data == "widget:"+id {
						t.Errorf("unexpected Mini App control while disabled: %q (%q)", button.Text, button.Data)
					}
				}
			}
			assertEvent := func(reply contractReply, moreLabel string) string {
				t.Helper()
				for _, action := range []string{"spend:", "scan:", "balance:", "history:"} {
					reply.button(t, action+id)
				}
				more := reply.button(t, "more:"+id)
				if more.Text != moreLabel {
					t.Errorf("More label = %q, want %q", more.Text, moreLabel)
				}
				if !tc.mini {
					assertNoMini(reply)
					return more.Data
				}

				reply.button(t, "invite:"+id)
				// The empty owner's invite gets one slot beyond the six-button budget.
				if len(reply.buttons) > 7 {
					t.Errorf("empty owner's event menu has %d buttons, want at most 7 including Invite", len(reply.buttons))
				}
				for _, button := range reply.buttons {
					if button.WebApp != nil {
						return more.Data
					}
				}
				t.Error("event menu is missing a Web App button")
				return more.Data
			}

			event := h.click(contractOwner, "open:"+id)
			more := h.click(contractOwner, assertEvent(event, "More"))
			for _, data := range []string{"people:" + id, "manage:" + id, "home", "events"} {
				more.button(t, data)
			}
			if tc.mini {
				more.button(t, "widget:"+id)
			} else {
				assertNoMini(more)
			}
			back := more.button(t, "open:"+id)
			assertEvent(h.click(contractOwner, back.Data), "More")

			if tc.mini {
				h.click(contractOwner, "lang:ru")
				assertEvent(h.click(contractOwner, "open:"+id), "Ещё")
			}
		})
	}
}
