package mini

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	authFixtureToken  = "dummy-mini-app-token"
	authFixtureName   = "Алёна + Лев"
	authFixtureUser   = `{"id":4503599627370495,"first_name":"Алёна + Лев","language_code":"ru"}`
	authFixtureMarker = "private-auth-fixture + &="
)

func authFixtureFields(date time.Time) map[string]string {
	return map[string]string{
		"auth_date": strconv.FormatInt(date.Unix(), 10),
		"user":      authFixtureUser,
		"extra":     authFixtureMarker,
	}
}

func signAuthFixture(token string, fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	lines := make([]string, len(keys))
	query := make([]string, len(keys)+1)
	for i, key := range keys {
		lines[i] = key + "=" + fields[key]
		// Deliberately send fields in a different order than they were signed.
		query[len(keys)-i] = url.QueryEscape(key) + "=" + url.QueryEscape(fields[key])
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	_, _ = secret.Write([]byte(token))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	_, _ = mac.Write([]byte(strings.Join(lines, "\n")))
	query[0] = "hash=" + hex.EncodeToString(mac.Sum(nil))
	return strings.Join(query, "&")
}

func TestValidateInitAcceptsSignedData(t *testing.T) {
	now := time.Unix(1_750_000_000, 0).UTC()
	for _, tc := range []struct {
		name      string
		offset    time.Duration
		signature bool
	}{
		{name: "with signature", signature: true},
		{name: "without signature"},
		{name: "exactly one hour old", offset: -time.Hour},
		{name: "exactly thirty seconds ahead", offset: 30 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := authFixtureFields(now.Add(tc.offset))
			if tc.signature {
				fields["signature"] = strings.Repeat("A", 86)
			}
			got, err := validateInit(signAuthFixture(authFixtureToken, fields), authFixtureToken, now)
			if err != nil {
				t.Fatalf("validateInit rejected valid data: %v", err)
			}
			if got.ID != 1<<52-1 || got.Name != authFixtureName || got.Language != "ru" {
				t.Errorf("unexpected identity: %+v", got)
			}
		})
	}
}

func TestValidateInitRejectsInvalidDataWithoutEcho(t *testing.T) {
	now := time.Unix(1_750_000_000, 0).UTC()
	signed := func(key, value string) string {
		fields := authFixtureFields(now)
		if value == "" {
			delete(fields, key)
		} else {
			fields[key] = value
		}
		return signAuthFixture(authFixtureToken, fields)
	}
	withUser := func(user string) string { return signed("user", user) }
	valid := signed("", "")
	hash, body, _ := strings.Cut(valid, "&")
	for _, tc := range []struct {
		name  string
		raw   string
		token string
	}{
		{name: "empty query"},
		{name: "missing hash", raw: body},
		{name: "missing auth date", raw: signed("auth_date", "")},
		{name: "missing user", raw: signed("user", "")},
		{name: "duplicate hash", raw: valid + "&" + hash},
		{name: "duplicate auth date", raw: valid + "&auth_date=" + strconv.FormatInt(now.Unix(), 10)},
		{name: "duplicate user", raw: valid + "&user=" + url.QueryEscape(authFixtureUser)},
		{name: "duplicate extra field", raw: valid + "&extra=" + url.QueryEscape(authFixtureMarker)},
		{name: "duplicate signature", raw: signed("signature", "fixture") + "&signature=fixture"},
		{name: "tampered extra field", raw: strings.Replace(valid, "extra=", "extra=tampered-", 1)},
		{name: "tampered signature", raw: strings.Replace(signed("signature", "fixture"), "signature=fixture", "signature=tampered", 1)},
		{name: "expired", raw: signAuthFixture(authFixtureToken, authFixtureFields(now.Add(-time.Hour-time.Second)))},
		{name: "future", raw: signAuthFixture(authFixtureToken, authFixtureFields(now.Add(31*time.Second)))},
		{name: "wrong token", raw: valid, token: "wrong-dummy-token"},
		{name: "zero ID", raw: withUser(`{"id":0}`)},
		{name: "negative ID", raw: withUser(`{"id":-1}`)},
		{name: "ID over 52 bits", raw: withUser(`{"id":4503599627370496}`)},
		{name: "missing ID", raw: withUser(`{}`)},
		{name: "malformed user JSON", raw: withUser(`{"id":`)},
		{name: "malformed auth date", raw: signed("auth_date", authFixtureMarker)},
		{name: "malformed query escape", raw: valid + "&bad=%ZZ"},
		{name: "malformed hash", raw: "hash=not-hex&" + body},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := tc.token
			if token == "" {
				token = authFixtureToken
			}
			_, err := validateInit(tc.raw, token, now)
			if err == nil {
				t.Fatal("validateInit accepted invalid data")
			}
			for _, private := range []string{tc.raw, authFixtureMarker, url.QueryEscape(authFixtureMarker), authFixtureName, url.QueryEscape(authFixtureName)} {
				if private != "" && strings.Contains(err.Error(), private) {
					t.Fatal("validation error exposed init data")
				}
			}
		})
	}
}
