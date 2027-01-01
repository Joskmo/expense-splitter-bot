package domain

import (
	"cmp"
	"errors"
	"maps"
	"math/bits"
	"slices"
)

func expenseShares(amount int64, split []int) map[int]int64 {
	seats := int64(len(split))
	base, extra := amount/seats, amount%seats
	shares := make(map[int]int64, len(split))
	for i, id := range split {
		shares[id] += base
		if int64(i) < extra {
			shares[id]++
		}
	}
	return shares
}

func (e *Event) legacyExpenseWeights(x *Expense) map[int]int64 {
	if x.LegacyShares != nil {
		return x.LegacyShares
	}
	// The roster keeps inactive seats too. A dependent of any historical
	// share holder makes an equal split by share-holder ID ambiguous.
	for _, m := range e.Members {
		if _, present := x.Shares[m.Sponsor]; m.Sponsor != 0 && present {
			return maps.Clone(x.Shares)
		}
	}
	ids := slices.Sorted(maps.Keys(x.Shares))
	if len(ids) != 0 && maps.Equal(expenseShares(x.Amount, ids), x.Shares) {
		weights := make(map[int]int64, len(ids))
		for _, id := range ids {
			weights[id] = 1
		}
		return weights
	}
	return maps.Clone(x.Shares)
}

func weightedExpenseShares(amount int64, weights map[int]int64) (map[int]int64, error) {
	var total int64
	for _, weight := range weights {
		if weight < 0 || weight > maxAmount-total {
			return nil, errors.New("invalid historical expense shares")
		}
		total += weight
	}
	if total == 0 {
		return nil, errors.New("invalid historical expense shares")
	}

	type remainder struct {
		id    int
		value uint64
	}
	shares := make(map[int]int64, len(weights))
	remainders := make([]remainder, 0, len(weights))
	left := amount
	for id, weight := range weights {
		// Use a 128-bit product before division to avoid overflowing int64.
		hi, lo := bits.Mul64(uint64(amount), uint64(weight))
		whole, frac := bits.Div64(hi, lo, uint64(total))
		shares[id] = int64(whole)
		left -= int64(whole)
		if frac != 0 {
			remainders = append(remainders, remainder{id, frac})
		}
	}
	slices.SortFunc(remainders, func(a, b remainder) int {
		if a.value != b.value {
			return cmp.Compare(b.value, a.value)
		}
		return cmp.Compare(a.id, b.id)
	})
	for _, r := range remainders[:int(left)] {
		shares[r.id]++
	}
	return shares, nil
}
