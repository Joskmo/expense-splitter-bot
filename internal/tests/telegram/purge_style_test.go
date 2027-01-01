package telegram_test

import (
	"encoding/json"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestPurgeConfirmationButtonStyles(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = []domain.Item{{Name: "Jam", Amount: 1099, Quantity: 1}}
	h.click(contractOwner, "scan:"+id)
	d := h.photo("sample")
	h.click(contractOwner, savedUXButton(t, d, "Save", true))
	list := h.click(contractOwner, "history:"+id)
	detail := h.click(contractOwner, savedUXButton(t, list, "#1", false))
	confirm := h.click(contractOwner, savedUXButton(t, detail, "Delete permanently", true))

	const yesText = "Yes, delete forever"
	const cancelText = "Cancel"
	buttons := make(map[string]map[string]string)
	for _, button := range confirm.buttons {
		if button.Text != yesText && button.Text != cancelText {
			continue
		}
		data, err := json.Marshal(button)
		if err != nil {
			t.Fatalf("marshal %q button: %v", button.Text, err)
		}
		var fields map[string]string
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatalf("unmarshal %q button: %v", button.Text, err)
		}
		buttons[button.Text] = fields
	}

	yes, ok := buttons[yesText]
	if !ok {
		t.Fatalf("missing %q button", yesText)
	}
	if yes["style"] != "danger" || yes["callback_data"] == "" {
		t.Errorf("%q button must serialize with style danger and nonempty callback_data; got %v", yesText, yes)
	}
	cancel, ok := buttons[cancelText]
	if !ok {
		t.Fatalf("missing %q button", cancelText)
	}
	if style, present := cancel["style"]; present {
		t.Errorf("%q button must omit style; got %q", cancelText, style)
	}
}
