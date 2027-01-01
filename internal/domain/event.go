package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var errNotOwner = errors.New("only the event owner may do this")

type Event struct {
	ID, Title string
	Owner     int64
	Days      int
	Currency  string
	Members   []Member
	Expenses  []Expense

	// PurgedExpenses maps removed one-based expense numbers to replay digests.
	PurgedExpenses map[int]string `json:",omitempty"`
}

type Member struct {
	ID         int
	Name       string
	UserID     int64
	Sponsor    int
	Active     bool
	InviteHash string
	Expires    time.Time
}

func NewEvent(id, title string, owner int64, name string) (*Event, error) {
	if strings.TrimSpace(id) == "" || owner == 0 {
		return nil, errors.New("event ID and owner are required")
	}
	title = strings.TrimSpace(title)
	if !validText(title, 64) {
		return nil, errors.New("title must have 1–64 characters")
	}
	name = strings.TrimSpace(name)
	if !validText(name, 48) {
		return nil, errors.New("name must have 1–48 characters")
	}
	return &Event{
		ID: id, Title: title, Owner: owner, Days: 7,
		Members: []Member{{ID: 1, Name: name, UserID: owner, Active: true}},
	}, nil
}

func (e *Event) MemberFor(uid int64) (Member, bool) {
	if uid != 0 {
		for _, m := range e.Members {
			if m.Active && m.UserID == uid {
				return m, true
			}
		}
	}
	return Member{}, false
}

func (e *Event) SetDays(actor int64, days int) error {
	if !e.isOwner(actor) {
		return errNotOwner
	}
	if days < 1 || days > 365 {
		return errors.New("invite lifetime must be 1–365 days")
	}
	e.Days = days
	return nil
}

// CurrencyCode returns RUB for legacy events with no stored currency.
func (e *Event) CurrencyCode() string {
	if e.Currency == "" {
		return legacyCurrency
	}
	return e.Currency
}

func (e *Event) SetCurrency(actor int64, code string) error {
	if !e.isOwner(actor) {
		return errNotOwner
	}
	if len(e.Expenses) != 0 {
		return errors.New("currency cannot be changed after recording expenses")
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if _, err := CurrencyScale(code); err != nil {
		return err
	}
	e.Currency = code
	return nil
}

func (e *Event) Add(actor int64, name string, sponsor int) (int, error) {
	if !e.isOwner(actor) {
		return 0, errNotOwner
	}
	name = strings.TrimSpace(name)
	if !validText(name, 48) {
		return 0, errors.New("name must have 1–48 characters")
	}
	if sponsor != 0 {
		m := e.member(sponsor)
		if m == nil || !m.Active || m.Sponsor != 0 {
			return 0, errors.New("sponsor must be an active nondependent member")
		}
	}
	for _, m := range e.Members {
		if m.Active && strings.EqualFold(m.Name, name) {
			return 0, errors.New("member name is already in use")
		}
	}
	id := len(e.Members) + 1
	e.Members = append(e.Members, Member{ID: id, Name: name, Sponsor: sponsor, Active: true})
	return id, nil
}

func (e *Event) Issue(actor int64, id int, now time.Time) (string, error) {
	if !e.isOwner(actor) {
		return "", errNotOwner
	}
	m := e.member(id)
	if m == nil || !m.pending() {
		return "", errors.New("member is not pending an invite")
	}
	var random [24]byte
	rand.Read(random[:])
	token := base64.RawURLEncoding.EncodeToString(random[:])
	m.InviteHash = Hash(token)
	m.Expires = now.Add(time.Duration(e.Days) * 24 * time.Hour)
	return token, nil
}

func Hash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func (e *Event) Claim(uid int64, token string, now time.Time) error {
	if uid == 0 || token == "" {
		return errors.New("user ID and invite token are required")
	}
	if _, ok := e.MemberFor(uid); ok {
		return errors.New("user is already a member")
	}
	digest := Hash(token)
	for i := range e.Members {
		m := &e.Members[i]
		if m.pending() && m.InviteHash == digest && now.Before(m.Expires) {
			m.UserID = uid
			m.revokeInvite()
			return nil
		}
	}
	return errors.New("invite token is invalid or expired")
}

func (e *Event) Kick(actor int64, id int) error {
	if !e.isOwner(actor) {
		return errNotOwner
	}
	m := e.member(id)
	if m == nil || !m.Active || id == 1 {
		return errors.New("member cannot be kicked")
	}
	for i := range e.Members {
		m := &e.Members[i]
		if m.ID == id || m.Sponsor == id {
			m.Active = false
			m.revokeInvite()
		}
	}
	return nil
}

func (e *Event) isOwner(actor int64) bool { return actor != 0 && actor == e.Owner }

// Members are appended in ID order and never removed.
func (e *Event) member(id int) *Member {
	if id < 1 || id > len(e.Members) {
		return nil
	}
	return &e.Members[id-1]
}

func (m *Member) pending() bool { return m.Active && m.UserID == 0 && m.Sponsor == 0 }

func (m *Member) revokeInvite() {
	m.InviteHash = ""
	m.Expires = time.Time{}
}

func validText(text string, maxRunes int) bool {
	return text != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= maxRunes
}
