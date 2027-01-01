package application

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func ValidItems(items []domain.Item) bool {
	if len(items) == 0 || len(items) > 80 {
		return false
	}
	var total int64
	for _, item := range items {
		if strings.TrimSpace(item.Name) == "" || !utf8.ValidString(item.Name) || utf8.RuneCountInString(item.Name) > 80 ||
			item.Amount > 1e12-total {
			return false
		}
		if _, err := item.Portion(item.Units()); err != nil {
			return false
		}
		total += item.Amount
	}
	return true
}

func ValidReceiptName(raw, trimmed string) bool {
	return trimmed != "" && utf8.ValidString(trimmed) && utf8.RuneCountInString(trimmed) <= 80 &&
		!strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' })
}

func ValidToken(token string) bool {
	return len(token) > 0 && len(token) <= 64 && !strings.ContainsFunc(token, func(c rune) bool {
		return !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-')
	})
}

func PendingHostRequest(user access.User) bool {
	return user.Guest && user.Requested && !user.Blocked
}

func AdminUserName(name string) string {
	// Collapse whitespace and strip non-graphic runes, including bidi controls.
	name = strings.Join(strings.FieldsFunc(name, func(ch rune) bool {
		return unicode.IsSpace(ch) || !unicode.IsGraphic(ch)
	}), " ")
	if name == "" {
		return "—"
	}
	if chars := []rune(name); len(chars) > 32 {
		return string(chars[:31]) + "…"
	}
	return name
}
