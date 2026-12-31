package domain

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
)

const legacyCurrency = "RUB"

var ErrCurrencyMismatch = errors.New("currency does not match the event currency")

// CurrencyScale returns the standard number of decimal places for code.
func CurrencyScale(code string) (int, error) {
	unit, err := currency.ParseISO(code)
	if err != nil || unit.String() == "XXX" || unit.String() == "XTS" {
		return 0, fmt.Errorf("invalid currency code %q", code)
	}
	scale, _ := currency.Standard.Rounding(unit)
	return scale, nil
}

// CurrencyForLanguage infers legal tender from the language tag's region.
func CurrencyForLanguage(tag string) string {
	const fallback = "USD"
	locale, err := language.Parse(strings.TrimSpace(tag))
	if err != nil {
		return fallback
	}
	region, _ := locale.Region()
	if unit, ok := currency.FromRegion(region); ok && unit.String() != "XXX" {
		return unit.String()
	}
	return fallback
}
