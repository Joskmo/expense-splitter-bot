package mini

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
)

var errInvalidInitData = errors.New("invalid Telegram Mini App init data")

func validateInit(raw, token string, now time.Time) (miniapp.MiniUser, error) {
	if token == "" {
		return miniapp.MiniUser{}, errInvalidInitData
	}

	fields := make(map[string]string)
	keys := make([]string, 0)
	for pair := range strings.SplitSeq(raw, "&") {
		rawKey, rawValue, ok := strings.Cut(pair, "=")
		if !ok || strings.ContainsRune(pair, ';') {
			return miniapp.MiniUser{}, errInvalidInitData
		}
		key, err := url.QueryUnescape(rawKey)
		if err != nil || key == "" || strings.ContainsAny(key, "=\r\n") {
			return miniapp.MiniUser{}, errInvalidInitData
		}
		value, err := url.QueryUnescape(rawValue)
		if err != nil || strings.ContainsAny(value, "\r\n") {
			return miniapp.MiniUser{}, errInvalidInitData
		}
		if _, exists := fields[key]; exists {
			return miniapp.MiniUser{}, errInvalidInitData
		}
		fields[key] = value
		if key != "hash" {
			keys = append(keys, key)
		}
	}

	hash := fields["hash"]
	if len(hash) != hex.EncodedLen(sha256.Size) {
		return miniapp.MiniUser{}, errInvalidInitData
	}
	provided, err := hex.DecodeString(hash)
	if err != nil {
		return miniapp.MiniUser{}, errInvalidInitData
	}

	// Telegram's bot-token check signs every field except hash, including signature.
	sort.Strings(keys)
	lines := make([]string, len(keys))
	for i, key := range keys {
		lines[i] = key + "=" + fields[key]
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	_, _ = secret.Write([]byte(token))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	_, _ = mac.Write([]byte(strings.Join(lines, "\n")))
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return miniapp.MiniUser{}, errInvalidInitData
	}

	seconds, err := strconv.ParseUint(fields["auth_date"], 10, 63)
	if err != nil || seconds == 0 {
		return miniapp.MiniUser{}, errInvalidInitData
	}
	if age := now.Sub(time.Unix(int64(seconds), 0)); age > time.Hour || age < -30*time.Second {
		return miniapp.MiniUser{}, errInvalidInitData
	}

	var user struct {
		ID        int64  `json:"id"`
		FirstName string `json:"first_name"`
		Language  string `json:"language_code"`
	}
	if err := json.Unmarshal([]byte(fields["user"]), &user); err != nil || user.ID <= 0 || user.ID >= 1<<52 {
		return miniapp.MiniUser{}, errInvalidInitData
	}
	return miniapp.MiniUser{ID: user.ID, Name: user.FirstName, Language: user.Language}, nil
}
