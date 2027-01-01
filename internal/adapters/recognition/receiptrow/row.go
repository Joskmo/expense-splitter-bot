// Package receiptrow decodes item rows shared by the fiscal and receipt parsers.
package receiptrow

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// Row is a JSON receipt line with its net sum in minor currency units.
type Row struct {
	Name              string          `json:"name"`
	Sum               int64           `json:"sum"`
	Quantity          json.RawMessage `json:"quantity"`
	MeasureOfQuantity json.RawMessage `json:"measureOfQuantity"`
}

// Item preserves the net sum and sets a quantity only for whole piece counts.
func (r Row) Item() domain.Item {
	item := domain.Item{Name: r.Name, Amount: r.Sum}
	if r.MeasureOfQuantity != nil && string(r.MeasureOfQuantity) != "null" {
		// Fiscal tag 2108 uses code 0 for pieces.
		if code, ok := wholeNumber(r.MeasureOfQuantity); !ok || code != 0 {
			return item
		}
	}
	if count, ok := wholeNumber(r.Quantity); ok && count >= 2 && count <= domain.MaxQuantity {
		item.Quantity = int(count)
	}
	return item
}

func wholeNumber(raw json.RawMessage) (uint64, bool) {
	text := string(raw)
	if strings.HasPrefix(text, `"`) && json.Unmarshal(raw, &text) != nil {
		return 0, false
	}
	whole, frac, decimal := strings.Cut(text, ".")
	if decimal && (frac == "" || strings.Trim(frac, "0") != "") {
		return 0, false
	}
	n, err := strconv.ParseUint(whole, 10, 64)
	return n, err == nil
}
