package telegram_test

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestSpendUXAmountWaitsForCommentAndCanBeEdited(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.update(id, func(e *domain.Event) error {
		_, err := e.Add(contractOwner, "Jamie Guest", 0)
		return err
	})
	before := h.event(id)
	h.click(contractOwner, "open:"+id)
	h.click(contractOwner, "spend:"+id)

	prompt := h.text(contractOwner, "12.50")
	prompt.contains(t, "RUB")
	requireSpendUXAmounts(t, prompt.text, "12.50")
	prompt.button(t, "spend:"+id)
	if !reflect.DeepEqual(before, h.event(id)) {
		t.Fatal("entering only an amount changed the event")
	}

	h.click(contractOwner, "spend:"+id)
	prompt = h.text(contractOwner, "19.46")
	prompt.contains(t, "RUB")
	requireSpendUXAmounts(t, prompt.text, "19.46")
	h.text(contractOwner, "   ")
	if !reflect.DeepEqual(before, h.event(id)) {
		t.Fatal("editing the amount or submitting a blank comment changed the event")
	}

	const comment = "market vegetables and tea"
	saved := h.text(contractOwner, comment)
	saved.contains(t, comment)
	saved.button(t, "spend:"+id)
	saved.button(t, "history:"+id)
	requireSpendUXAmounts(t, saved.text, "19.46", "9.73")
	after := h.event(id)
	if reflect.DeepEqual(before, after) {
		t.Fatal("a valid comment did not save the expense")
	}

	h.text(contractOwner, comment)
	if !reflect.DeepEqual(after, h.event(id)) {
		t.Fatal("repeating the comment saved the expense again")
	}
}

func TestSpendUXRejectsInvalidAmountsAndKeepsOneLineEntry(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	before := h.event(id)
	h.click(contractOwner, "open:"+id)
	h.click(contractOwner, "spend:"+id)

	for _, input := range []string{"-2.50", "0 food", "not an amount"} {
		h.text(contractOwner, input)
		if !reflect.DeepEqual(before, h.event(id)) {
			t.Fatalf("invalid input %q changed the event", input)
		}
	}

	saved := h.text(contractOwner, "12.50 food")
	saved.contains(t, "food")
	saved.button(t, "history:"+id)
	requireSpendUXAmounts(t, saved.text, "12.50")
	if reflect.DeepEqual(before, h.event(id)) {
		t.Fatal("one-line entry did not save the expense")
	}
}

func TestSpendUXHistoryShowsFiveNewestExpensesPerPage(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.click(contractOwner, "open:"+id)

	empty := h.click(contractOwner, "history:"+id)
	empty.button(t, "open:"+id)
	if !regexp.MustCompile(`(?i)\b(empty|nothing|no (expenses|spending|entries|records|activity|transactions|one)|first expense|add an expense|not .*yet|n't .*expenses)\b`).MatchString(empty.text) {
		t.Fatalf("empty history did not explain that there were no expenses: %q", empty.text)
	}

	comments := []string{
		"orchard apples", "picnic blankets", "train tickets", "sparkling water",
		"paper cups", "cherry pastries", "supper <menu> & tea",
	}
	h.update(id, func(e *domain.Event) error {
		for i, comment := range comments {
			key := fmt.Sprintf("history-test-%d", i)
			amount := int64((i+1)*100 + 25)
			if err := e.Record(contractOwner, key, amount, comment, nil); err != nil {
				return err
			}
		}
		return nil
	})

	first := h.click(contractOwner, "history:"+id)
	first.button(t, "history:"+id+":1")
	first.button(t, "open:"+id)
	first.contains(t, "Quinn Owner")
	second := h.click(contractOwner, "history:"+id+":1")
	second.button(t, "open:"+id)
	second.contains(t, "Quinn Owner")

	for _, page := range []struct {
		text     string
		low, end int
	}{
		{first.text, 2, len(comments)},
		{second.text, 0, 2},
	} {
		last := -1
		for i := len(comments) - 1; i >= 0; i-- {
			comment := comments[i]
			pos := strings.Index(page.text, comment)
			if i < page.low || i >= page.end {
				if pos >= 0 {
					t.Fatalf("history page contains an expense from another page: %q", comment)
				}
				continue
			}
			if pos <= last {
				t.Fatalf("history is missing %q or lists it out of order: %q", comment, page.text)
			}
			last = pos
			requireSpendUXAmounts(t, page.text, fmt.Sprintf("%d.25", i+1))
		}
	}
}

func requireSpendUXAmounts(t *testing.T, text string, amounts ...string) {
	t.Helper()
	for _, amount := range amounts {
		pattern := strings.ReplaceAll(regexp.QuoteMeta(amount), `\.`, `[.,]`)
		if strings.HasSuffix(amount, "0") {
			pattern += "?"
		}
		if !regexp.MustCompile(`(^|[^0-9])` + pattern + `([^0-9]|$)`).MatchString(text) {
			t.Errorf("reply does not show amount %s: %q", amount, text)
		}
	}
}
