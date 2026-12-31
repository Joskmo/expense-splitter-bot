package domain_test

import (
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestEventCurrencyDefaultsToRUB(t *testing.T) {
	event := &domain.Event{Currency: ""}
	if got := event.CurrencyCode(); got != "RUB" {
		t.Errorf("blank CurrencyCode() = %q, want RUB", got)
	}

	event = newCurrencyTestEvent(t)
	if got := event.CurrencyCode(); got != "RUB" {
		t.Errorf("new event CurrencyCode() = %q, want RUB", got)
	}
}

func TestEventSetCurrencyNormalizesAndStoresCode(t *testing.T) {
	event := newCurrencyTestEvent(t)
	if err := event.SetCurrency(currencyTestOwner, " \tkwd\n"); err != nil {
		t.Fatal(err)
	}
	if event.Currency != "KWD" || event.CurrencyCode() != "KWD" {
		t.Errorf("stored currency = %q, CurrencyCode() = %q; want KWD for both", event.Currency, event.CurrencyCode())
	}
}

func TestEventSetCurrencyRejectsChangesWithoutMutatingCurrency(t *testing.T) {
	for _, tc := range []struct {
		name        string
		actor       int64
		code        string
		withExpense bool
	}{
		{name: "blank", actor: currencyTestOwner, code: "  "},
		{name: "malformed", actor: currencyTestOwner, code: "US"},
		{name: "unknown", actor: currencyTestOwner, code: "ZZZ"},
		{name: "no currency", actor: currencyTestOwner, code: " xxx "},
		{name: "testing currency", actor: currencyTestOwner, code: "XTS"},
		{name: "non-owner", actor: currencyTestOwner + 1, code: "JPY"},
		{name: "after expense", actor: currencyTestOwner, code: "JPY", withExpense: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := newCurrencyTestEvent(t)
			if err := event.SetCurrency(currencyTestOwner, "EUR"); err != nil {
				t.Fatal(err)
			}
			if tc.withExpense {
				if err := event.Record(currencyTestOwner, "expense-1", 300, "Lunch", nil); err != nil {
					t.Fatalf("record expense: %v", err)
				}
			}
			if err := event.SetCurrency(tc.actor, tc.code); err == nil {
				t.Errorf("SetCurrency(%d, %q) succeeded, want error", tc.actor, tc.code)
			}
			if event.Currency != "EUR" || event.CurrencyCode() != "EUR" {
				t.Errorf("rejected change left stored currency = %q, CurrencyCode() = %q; want EUR for both", event.Currency, event.CurrencyCode())
			}
		})
	}
}

const currencyTestOwner int64 = 123

func newCurrencyTestEvent(t *testing.T) *domain.Event {
	t.Helper()
	event, err := domain.NewEvent("currency-test", "Dinner", currencyTestOwner, "Owner")
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	return event
}

func TestCurrencyScaleUsesStandardMinorUnits(t *testing.T) {
	for _, tc := range []struct {
		code string
		want int
	}{
		{"JPY", 0},
		{"USD", 2},
		{"EUR", 2},
		{"CHF", 2},
		{"KWD", 3},
	} {
		t.Run(tc.code, func(t *testing.T) {
			got, err := domain.CurrencyScale(tc.code)
			if err != nil || got != tc.want {
				t.Errorf("CurrencyScale(%q) = %d, %v; want %d, nil", tc.code, got, err, tc.want)
			}
		})
	}
	if _, err := domain.CurrencyScale("ZZZ"); err == nil {
		t.Error(`CurrencyScale("ZZZ") succeeded, want error`)
	}
}

func TestCurrencyForLanguageUsesRegion(t *testing.T) {
	for _, tc := range []struct {
		tag, want string
	}{
		{"en-US", "USD"},
		{"en-GB", "GBP"},
		{"en-CA", "CAD"},
		{"ru-RU", "RUB"},
		{"de-DE", "EUR"},
		{"ja-JP", "JPY"},
		{"ja", "JPY"},
		{"ru", "RUB"},
		{"zz-ZZ", "USD"},
		{"", "USD"},
	} {
		if got := domain.CurrencyForLanguage(tc.tag); got != tc.want {
			t.Errorf("CurrencyForLanguage(%q) = %q, want %q", tc.tag, got, tc.want)
		}
	}
}

func TestParseMoneyReturnsExactMinorUnits(t *testing.T) {
	for _, tc := range []struct {
		code, input string
		want        int64
	}{
		{"JPY", "1", 1},
		{"JPY", "1000000000000", 1_000_000_000_000},
		{"USD", "12", 1200},
		{"USD", "12.3", 1230},
		{"EUR", "0.01", 1},
		{"KWD", "12.03", 12_030},
		{"KWD", "999999999.999", 999_999_999_999},
	} {
		got, err := domain.ParseMoney(tc.input, tc.code)
		if err != nil || got != tc.want {
			t.Errorf("ParseMoney(%q, %q) = %d, %v; want %d, nil", tc.input, tc.code, got, err, tc.want)
		}
	}
}

func TestParseMoneyRejectsInvalidAmounts(t *testing.T) {
	for _, tc := range []struct {
		code, input string
	}{
		{"USD", ""},
		{"USD", "0.00"},
		{"USD", "-0.01"},
		{"USD", "1e2"},
		{"USD", "1,25"},
		{"USD", "1/2"},
		{"USD", "1.25 USD"},
		{"USD", "1.230"},
		{"JPY", "1.0"},
		{"KWD", "0.0001"},
		{"JPY", "1000000000001"},
		{"JPY", "9223372036854775808"},
	} {
		if _, err := domain.ParseMoney(tc.input, tc.code); err == nil {
			t.Errorf("ParseMoney(%q, %q) succeeded, want error", tc.input, tc.code)
		}
	}
}

func TestFormatMoneyUsesFixedCurrencyPrecision(t *testing.T) {
	for _, tc := range []struct {
		code   string
		amount int64
		want   string
	}{
		{"JPY", -123, "-123"},
		{"JPY", 0, "0"},
		{"USD", 0, "0.00"},
		{"USD", 1230, "12.30"},
		{"EUR", -1, "-0.01"},
		{"KWD", 12_030, "12.030"},
		{"KWD", -1, "-0.001"},
	} {
		if got := domain.FormatMoney(tc.amount, tc.code); got != tc.want {
			t.Errorf("FormatMoney(%d, %q) = %q, want %q", tc.amount, tc.code, got, tc.want)
		}
	}
}

func TestLegacyAmountWrappersKeepTwoDecimalPlaces(t *testing.T) {
	got, err := domain.ParseAmount("12.34")
	if err != nil || got != 1234 {
		t.Errorf("ParseAmount(\"12.34\") = %d, %v; want 1234, nil", got, err)
	}
	if got := domain.FormatAmount(1234); got != "12.34" {
		t.Errorf("FormatAmount(1234) = %q, want 12.34", got)
	}
}
