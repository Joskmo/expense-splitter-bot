package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const maxAmount int64 = 1_000_000_000_000

var errInvalidAmount = errors.New("amount must be positive, within the limit, and use at most two decimal places")

func ParseAmount(input string) (int64, error) {
	amount, err := ParseMoney(strings.Replace(input, ",", ".", 1), legacyCurrency)
	if err != nil {
		return 0, errInvalidAmount
	}
	return amount, nil
}

func FormatAmount(amount int64) string {
	return FormatMoney(amount, legacyCurrency)
}

// ParseMoney converts a positive decimal amount to minor units without rounding.
func ParseMoney(input, code string) (int64, error) {
	scale, err := CurrencyScale(code)
	if err != nil {
		return 0, err
	}
	if amount, ok := parseMinorUnits(input, scale); ok {
		return amount, nil
	}
	return 0, fmt.Errorf("amount must be positive, within the limit, and use at most %d decimal places", scale)
}

func parseMinorUnits(input string, scale int) (int64, bool) {
	whole, fraction, hasPoint := strings.Cut(input, ".")
	if whole == "" || (hasPoint && (len(fraction) == 0 || len(fraction) > scale)) {
		return 0, false
	}
	var amount int64
	for _, digits := range []string{whole, fraction} {
		for i := range len(digits) {
			digit := digits[i]
			if digit < '0' || digit > '9' {
				return 0, false
			}
			amount = amount*10 + int64(digit-'0')
			if amount > maxAmount {
				return 0, false
			}
		}
	}
	for range scale - len(fraction) {
		amount *= 10
		if amount > maxAmount {
			return 0, false
		}
	}
	return amount, amount > 0
}

// FormatMoney formats minor units as a decimal, using legacy precision for an invalid code.
func FormatMoney(amount int64, code string) string {
	scale, err := CurrencyScale(code)
	if err != nil {
		scale = 2
	}
	if scale == 0 {
		return strconv.FormatInt(amount, 10)
	}
	factor := int64(1)
	for range scale {
		factor *= 10
	}
	whole, fraction := amount/factor, amount%factor
	if amount < 0 {
		return fmt.Sprintf("-%d.%0*d", -whole, scale, -fraction)
	}
	return fmt.Sprintf("%d.%0*d", whole, scale, fraction)
}
