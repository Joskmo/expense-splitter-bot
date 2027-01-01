package telegram_test

import "testing"

func TestTelegramButtonDesignHierarchy(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()

	checkHierarchy := func(t *testing.T) {
		t.Helper()

		menu := h.text(contractOwner, "/menu")
		newButton := menu.button(t, "new")
		if newButton.Style != "primary" {
			t.Errorf("/menu button %q (%q): style = %q, want %q", newButton.Text, newButton.Data, newButton.Style, "primary")
		}

		expense := h.click(contractOwner, "open:"+id)
		for _, tc := range []struct {
			data  string
			style string
		}{
			{"spend:" + id, "primary"},
			{"scan:" + id, "primary"},
			{"balance:" + id, ""},
			{"history:" + id, ""},
		} {
			button := expense.button(t, tc.data)
			if button.Style != tc.style {
				t.Errorf("expense button %q (%q): style = %q, want %q", button.Text, button.Data, button.Style, tc.style)
			}
		}
	}

	t.Run("default", checkHierarchy)
	t.Run("russian", func(t *testing.T) {
		h.click(contractOwner, "lang:ru")
		checkHierarchy(t)
	})
}
