package receipt

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	maxItems  = 80
	maxName   = 80
	maxAmount = 1_000_000_000_000
)

func jsonItems(raw string) ([]domain.Item, string) {
	var receipt struct {
		Total    int64           `json:"totalSum"`
		Currency json.RawMessage `json:"currency"`
		Items    []struct {
			Name string `json:"name"`
			Sum  int64  `json:"sum"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &receipt); err != nil || len(receipt.Items) > maxItems {
		return nil, ""
	}
	currency := jsonCurrency(receipt.Currency)
	if receipt.Currency != nil && currency == "" {
		return nil, ""
	}
	items := make([]domain.Item, len(receipt.Items))
	for i, row := range receipt.Items {
		items[i] = domain.Item{Name: row.Name, Amount: row.Sum}
	}
	if !validItems(items, receipt.Total) {
		return nil, ""
	}
	return items, currency
}

// jsonReceiptCurrency uses totalSum as a receipt marker, even when rows cannot be decoded.
func jsonReceiptCurrency(raw string) string {
	var receipt struct {
		Total    json.RawMessage `json:"totalSum"`
		Currency json.RawMessage `json:"currency"`
	}
	if err := json.Unmarshal([]byte(raw), &receipt); err != nil || receipt.Total == nil {
		return ""
	}
	return jsonCurrency(receipt.Currency)
}

func jsonCurrency(raw json.RawMessage) string {
	var code string
	if raw == nil || json.Unmarshal(raw, &code) != nil || code != strings.ToUpper(code) {
		return ""
	}
	if _, err := domain.CurrencyScale(code); err != nil {
		return ""
	}
	return code
}

func validItems(items []domain.Item, total int64) bool {
	if len(items) == 0 || len(items) > maxItems || total < 1 || total > maxAmount {
		return false
	}
	remaining := total
	for _, item := range items {
		if strings.TrimSpace(item.Name) == "" || !utf8.ValidString(item.Name) ||
			utf8.RuneCountInString(item.Name) > maxName || item.Amount <= 0 || item.Amount > remaining {
			return false
		}
		remaining -= item.Amount
	}
	return remaining == 0
}

func fiscalTotal(raw string) int64 {
	// Use the literal fields, without URL or percent decoding.
	params := strings.Split(raw, "&")
	if len(params) != 6 {
		return 0
	}
	fields := make(map[string]string, len(params))
	for _, param := range params {
		key, value, ok := strings.Cut(param, "=")
		if _, seen := fields[key]; !ok || seen {
			return 0
		}
		fields[key] = value
	}
	if fields["n"] != "1" || !validFiscalTime(fields["t"]) ||
		len(fields["fn"]) != 16 || !digits(fields["fn"]) || !digits(fields["i"]) || !digits(fields["fp"]) {
		return 0
	}
	total, err := domain.ParseAmount(fields["s"])
	if err != nil {
		return 0
	}
	return total
}

func validFiscalTime(s string) bool {
	layout := "20060102T1504"
	if len(s) == len(layout)+2 {
		layout += "05"
	}
	if len(s) != len(layout) || s[8] != 'T' || !digits(s[:8]) || !digits(s[9:]) {
		return false
	}
	timestamp, err := time.Parse(layout, s)
	return err == nil && timestamp.Year() > 0
}

func digits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
