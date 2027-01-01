package domain

import (
	"cmp"
	"errors"
	"maps"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

func expenseShares(amount int64, split []int) map[int]int64 {
	shares := make(map[int]int64, len(split))
	addExpenseShares(shares, amount, split)
	return shares
}

func addExpenseShares(shares map[int]int64, amount int64, split []int) {
	seats := int64(len(split))
	base, extra := amount/seats, amount%seats
	for i, id := range split {
		shares[id] += base
		if int64(i) < extra {
			shares[id]++
		}
	}
}

// draftExpenseShares uses validated portions in kept-row order. Without a
// historical split, it checks that no rows target seats and leaves allocation
// to the legacy weights.
func draftExpenseShares(d ExpenseDraft, items []Item, seats, split []int) (map[int]int64, error) {
	var shares map[int]int64
	shared := d.Amount
	for _, line := range d.Lines {
		var targetSplit []int
		if line.For != "" {
			var err error
			targetSplit, err = receiptTargetSplit(line.For, seats, split)
			if err != nil {
				return nil, err
			}
		}
		if line.Kept == 0 {
			continue
		}
		amount := items[0].Amount
		items = items[1:]
		if len(targetSplit) == 0 {
			continue
		}
		if shares == nil {
			shares = make(map[int]int64, len(split))
		}
		addExpenseShares(shares, amount, targetSplit)
		shared -= amount
	}
	if len(split) != 0 && shared != 0 {
		if shares == nil {
			return expenseShares(shared, split), nil
		}
		addExpenseShares(shares, shared, split)
	}
	return shares, nil
}

func receiptTargetSplit(targets string, seats, split []int) ([]int, error) {
	if len(seats) == 0 || len(seats) != len(split) {
		return nil, errors.New("receipt targeting requires the original seats")
	}
	ids := make(map[int]struct{})
	previous := 0
	for _, token := range strings.Split(targets, ",") {
		id, err := strconv.Atoi(token)
		if err != nil || id <= previous || strconv.Itoa(id) != token {
			return nil, errors.New("receipt targets must be strictly increasing seat IDs")
		}
		ids[id] = struct{}{}
		previous = id
	}
	// Select from the original split so rounding follows the original seat
	// order and a dependent's share is charged to its original sponsor.
	targetSplit := make([]int, 0, len(ids))
	for i, id := range seats {
		if _, ok := ids[id]; ok {
			targetSplit = append(targetSplit, split[i])
			delete(ids, id)
		}
	}
	if len(ids) != 0 {
		return nil, errors.New("receipt target is not an original seat")
	}
	return targetSplit, nil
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
