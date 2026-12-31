package domain

import "errors"

// MaxQuantity is the largest unit count allowed on an item.
const MaxQuantity = 1_000_000

func (i Item) validQuantity() bool {
	return i.Quantity >= 0 && i.Quantity <= MaxQuantity
}

// Units returns the item's quantity, treating a legacy zero as one unit.
func (i Item) Units() int {
	if i.Quantity == 0 {
		return 1
	}
	return i.Quantity
}

// Portion returns the item for keep units, with the amount rounded half up.
func (i Item) Portion(keep int) (Item, error) {
	if !i.validQuantity() {
		return Item{}, errors.New("invalid item quantity")
	}
	if i.Amount <= 0 || i.Amount > maxAmount {
		return Item{}, errInvalidAmount
	}
	units := i.Units()
	if keep < 1 || keep > units {
		return Item{}, errors.New("portion must keep between one and all units")
	}
	if keep == units {
		return i, nil
	}

	// The amount and quantity limits keep the numerator within int64.
	i.Amount = (i.Amount*int64(keep) + int64(units)/2) / int64(units)
	if i.Amount == 0 {
		return Item{}, errors.New("portion rounds to zero")
	}
	i.Quantity = keep
	return i, nil
}
