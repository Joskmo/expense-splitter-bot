package domain

import (
	"errors"
	"fmt"
	"strings"
)

const maxAmount int64 = 1_000_000_000_000

var errInvalidAmount = errors.New("amount must be positive, within the limit, and use at most two decimal places")

func ParseAmount(input string) (int64, error) {
	whole, fraction := input, ""
	if sep := strings.IndexAny(input, ".,"); sep >= 0 {
		whole, fraction = input[:sep], input[sep+1:]
		if len(fraction) < 1 || len(fraction) > 2 {
			return 0, errInvalidAmount
		}
	}
	if whole == "" {
		return 0, errInvalidAmount
	}
	var rubles int64
	for i := range len(whole) {
		digit := whole[i]
		if digit < '0' || digit > '9' {
			return 0, errInvalidAmount
		}
		rubles = rubles*10 + int64(digit-'0')
		if rubles > maxAmount/100 {
			return 0, errInvalidAmount
		}
	}
	amount, place := rubles*100, int64(10)
	for i := range len(fraction) {
		digit := fraction[i]
		if digit < '0' || digit > '9' {
			return 0, errInvalidAmount
		}
		amount += int64(digit-'0') * place
		place /= 10
	}
	if amount < 1 || amount > maxAmount {
		return 0, errInvalidAmount
	}
	return amount, nil
}

func FormatAmount(amount int64) string {
	whole, fraction := amount/100, amount%100
	if amount < 0 {
		return fmt.Sprintf("-%d.%02d", -whole, -fraction)
	}
	return fmt.Sprintf("%d.%02d", whole, fraction)
}
