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
)

type identity struct {
	ID             int64
	Name, Language string
}

var errInvalidInitData = errors.New("invalid Telegram Mini App init data")

func validateInit(raw, token string, now time.Time) (identity, error) {
	if token == "" {
		return identity{}, errInvalidInitData
	}

	fields := make(map[string]string)
	keys := make([]string, 0)
	for pair := range strings.SplitSeq(raw, "&") {
		rawKey, rawValue, ok := strings.Cut(pair, "=")
		if !ok || strings.ContainsRune(pair, ';') {
			return identity{}, errInvalidInitData
		}
		key, err := url.QueryUnescape(rawKey)
		if err != nil || key == "" || strings.ContainsAny(key, "=\r\n") {
			return identity{}, errInvalidInitData
		}
		value, err := url.QueryUnescape(rawValue)
		if err != nil || strings.ContainsAny(value, "\r\n") {
			return identity{}, errInvalidInitData
		}
		if _, exists := fields[key]; exists {
			return identity{}, errInvalidInitData
		}
		fields[key] = value
		if key != "hash" {
			keys = append(keys, key)
		}
	}

	hash := fields["hash"]
	if len(hash) != hex.EncodedLen(sha256.Size) {
		return identity{}, errInvalidInitData
	}
	provided, err := hex.DecodeString(hash)
	if err != nil {
		return identity{}, errInvalidInitData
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
		return identity{}, errInvalidInitData
	}

	seconds, err := strconv.ParseUint(fields["auth_date"], 10, 63)
	if err != nil || seconds == 0 {
		return identity{}, errInvalidInitData
	}
	if age := now.Sub(time.Unix(int64(seconds), 0)); age > time.Hour || age < -30*time.Second {
		return identity{}, errInvalidInitData
	}

	var user struct {
		ID        int64  `json:"id"`
		FirstName string `json:"first_name"`
		Language  string `json:"language_code"`
	}
	if err := json.Unmarshal([]byte(fields["user"]), &user); err != nil || user.ID <= 0 || user.ID >= 1<<52 {
		return identity{}, errInvalidInitData
	}
	return identity{ID: user.ID, Name: user.FirstName, Language: user.Language}, nil
}
