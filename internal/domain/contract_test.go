package domain_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const contractOwner int64 = 101

func contractEvent(t *testing.T) *domain.Event {
	t.Helper()
	e, err := domain.NewEvent("trip", "Weekend", contractOwner, "  Оля  ")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func contractOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func contractAdd(t *testing.T, e *domain.Event, name string, sponsor, wantID int) int {
	t.Helper()
	id, err := e.Add(contractOwner, name, sponsor)
	contractOK(t, err)
	if id != wantID {
		t.Fatalf("Add(%q) ID = %d, want %d", name, id, wantID)
	}
	return id
}

func TestContractEventDefaultsAndRange(t *testing.T) {
	e := contractEvent(t)
	if e.ID != "trip" || e.Title != "Weekend" || e.Owner != contractOwner || e.Days != 7 {
		t.Fatalf("wrong event defaults: %#v", e)
	}
	m, ok := e.MemberFor(contractOwner)
	if !ok || !m.Active || m.ID != 1 || m.Name != "Оля" || m.UserID != contractOwner {
		t.Fatalf("owner lookup = %#v, %v", m, ok)
	}
	for _, days := range []int{1, 365} {
		contractOK(t, e.SetDays(contractOwner, days))
		if e.Days != days {
			t.Fatalf("Days = %d, want %d", e.Days, days)
		}
	}
	for _, days := range []int{0, 366} {
		if err := e.SetDays(contractOwner, days); err == nil || e.Days != 365 {
			t.Errorf("SetDays(%d) = %v, Days = %d; want rejection and unchanged days", days, err, e.Days)
		}
	}
	for _, title := range []string{"", strings.Repeat("я", 65)} {
		if _, err := domain.NewEvent("trip", title, contractOwner, "Оля"); err == nil {
			t.Errorf("accepted invalid title %q", title)
		}
	}
	_, err := domain.NewEvent("trip", strings.Repeat("я", 64), contractOwner, "Оля")
	contractOK(t, err)
}

func TestContractMembershipValidationDoesNotConsumeIDs(t *testing.T) {
	e := contractEvent(t)
	pending := contractAdd(t, e, "  Алиса ", 0, 2)
	dependent := contractAdd(t, e, "Child", pending, 3)
	for _, tt := range []struct {
		actor   int64
		name    string
		sponsor int
	}{
		{actor: 202, name: "Guest"},
		{actor: contractOwner, name: " АЛИСА "},
		{actor: contractOwner, name: " "},
		{actor: contractOwner, name: strings.Repeat("я", 49)},
		{actor: contractOwner, name: "Bad sponsor", sponsor: 99},
		{actor: contractOwner, name: "Nested", sponsor: dependent},
	} {
		if _, err := e.Add(tt.actor, tt.name, tt.sponsor); err == nil {
			t.Errorf("Add(%d, %q, %d) succeeded", tt.actor, tt.name, tt.sponsor)
		}
	}
	contractAdd(t, e, strings.Repeat("я", 48), 0, 4)
	if err := e.Kick(202, pending); err == nil {
		t.Fatal("non-owner kicked a member")
	}
	if err := e.Kick(contractOwner, 1); err == nil {
		t.Fatal("owner was kicked")
	}
	contractOK(t, e.Kick(contractOwner, pending))
	if _, err := e.Add(contractOwner, "Inactive sponsor", pending); err == nil {
		t.Fatal("accepted an inactive sponsor")
	}
	contractAdd(t, e, "алиса", 0, 5)
	contractAdd(t, e, "Child", 0, 6)
}

func TestContractInviteRotationExpiryAndSingleUse(t *testing.T) {
	const guest int64 = 202
	e := contractEvent(t)
	id := contractAdd(t, e, "Guest", 0, 2)
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	old, err := e.Issue(contractOwner, id, now)
	contractOK(t, err)
	token, err := e.Issue(contractOwner, id, now)
	contractOK(t, err)
	if token == old || len(token) > 40 || !regexp.MustCompile(`^[A-Za-z0-9._~=-]+$`).MatchString(token) {
		t.Fatal("rotation did not produce a distinct URL-safe token of at most 40 bytes")
	}
	sum := sha256.Sum256([]byte(token))
	if got := domain.Hash(token); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("Hash(token) = %q, want SHA-256 hex", got)
	}
	var pending domain.Member
	for _, m := range e.Members {
		if m.ID == id {
			pending = m
			break
		}
	}
	if pending.InviteHash != hex.EncodeToString(sum[:]) || !pending.Expires.After(now) {
		t.Fatal("pending member did not store the rotated digest and a future expiry")
	}
	if _, err := e.Issue(guest, id, now); err == nil {
		t.Fatal("non-owner issued an invite")
	}
	if err := e.Claim(guest, old, now); err == nil {
		t.Fatal("rotated token still works")
	}
	if err := e.Claim(guest, token, pending.Expires); err == nil {
		t.Fatal("token was accepted at its expiry boundary")
	}
	now = pending.Expires
	token, err = e.Issue(contractOwner, id, now)
	contractOK(t, err)
	for _, uid := range []int64{0, contractOwner} {
		if err := e.Claim(uid, token, now); err == nil {
			t.Errorf("invalid claimant %d was accepted", uid)
		}
	}
	contractOK(t, e.Claim(guest, token, now))
	if m, ok := e.MemberFor(guest); !ok || m.ID != id || m.UserID != guest {
		t.Fatalf("claimed member lookup = %#v, %v", m, ok)
	}
	if err := e.Claim(303, token, now); err == nil {
		t.Fatal("claimed token was reused")
	}
	if _, err := e.Issue(contractOwner, id, now); err == nil {
		t.Fatal("issued a new invite for a linked member")
	}
	contractOK(t, e.Kick(contractOwner, id))
	if _, ok := e.MemberFor(guest); ok {
		t.Fatal("kicked member is still linked in MemberFor")
	}
}

func TestContractSplitSnapshotsAndSettlement(t *testing.T) {
	const guest int64 = 202
	e := contractEvent(t)
	pending := contractAdd(t, e, "Pending", 0, 2)
	linked := contractAdd(t, e, "Linked", 0, 3)
	contractAdd(t, e, "Child", pending, 4)
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	token, err := e.Issue(contractOwner, linked, now)
	contractOK(t, err)
	contractOK(t, e.Claim(guest, token, now))
	pendingToken, err := e.Issue(contractOwner, pending, now)
	contractOK(t, err)

	contractOK(t, e.Record(guest, "food", 11, "Food", nil))
	// Four seats get 3, 3, 3, 2 kopecks; seat 4 is billed to seat 2.
	firstShares := map[int]int64{1: 3, 2: 5, 3: 3}
	if len(e.Expenses) != 1 || e.Expenses[0].Payer != linked || !maps.Equal(e.Expenses[0].Shares, firstShares) {
		t.Fatalf("wrong first expense: %#v", e.Expenses)
	}
	contractOK(t, e.Kick(contractOwner, pending))
	if err := e.Claim(303, pendingToken, now); err == nil {
		t.Fatal("kicked member's pending invite still works")
	}
	if got := e.Balances(); !maps.Equal(got, map[int]int64{1: -3, 2: -5, 3: 8}) {
		t.Fatalf("kick changed historical balances: %v", got)
	}
	contractOK(t, e.Record(contractOwner, "cab", 5, "Cab", nil))
	if len(e.Expenses) != 2 || !maps.Equal(e.Expenses[0].Shares, firstShares) ||
		!maps.Equal(e.Expenses[1].Shares, map[int]int64{1: 3, 3: 2}) {
		t.Fatalf("wrong snapshots after kick and second expense: %#v", e.Expenses)
	}
	want := map[int]int64{1: -1, 2: -5, 3: 6}
	if got := e.Balances(); !maps.Equal(got, want) {
		t.Fatalf("Balances() = %v, want %v", got, want)
	}
	transfers := slices.Clone(e.Transfers())
	net := make(map[int]int64)
	for _, tr := range transfers {
		if tr.Amount <= 0 || want[tr.From] >= 0 || want[tr.To] <= 0 {
			t.Fatalf("invalid settlement transfer: %#v", tr)
		}
		net[tr.From] -= tr.Amount
		net[tr.To] += tr.Amount
	}
	if !maps.Equal(net, want) {
		t.Fatalf("transfers %v settle %v, want %v", transfers, net, want)
	}
	for range 8 {
		if got := e.Transfers(); !slices.Equal(got, transfers) {
			t.Fatalf("non-deterministic transfers: %v then %v", transfers, got)
		}
	}
}

func TestContractRecordValidationAndDuplicate(t *testing.T) {
	e := contractEvent(t)
	const key = "receipt"
	for _, tt := range []struct {
		label   string
		actor   int64
		key     string
		amount  int64
		comment string
		items   []domain.Item
	}{
		{"unlinked payer", 202, key, 5, "Food", nil},
		{"blank key", contractOwner, " \t", 5, "Food", nil},
		{"zero amount", contractOwner, key, 0, "Food", nil},
		{"over cap", contractOwner, key, 1_000_000_000_001, "Food", nil},
		{"missing comment", contractOwner, key, 5, "", nil},
		{"long comment", contractOwner, key, 5, strings.Repeat("я", 161), nil},
		{"item sum mismatch", contractOwner, key, 5, "Food", []domain.Item{{Name: "Tea", Amount: 4}}},
		{"zero item", contractOwner, key, 5, "Food", []domain.Item{{Name: "Tea", Amount: 5}, {Name: "Cake", Amount: 0}}},
	} {
		t.Run(tt.label, func(t *testing.T) {
			if err := e.Record(tt.actor, tt.key, tt.amount, tt.comment, tt.items); err == nil || len(e.Expenses) != 0 {
				t.Fatalf("Record = %v, expenses = %#v; want rejection without mutation", err, e.Expenses)
			}
		})
	}
	comment := strings.Repeat("я", 160)
	items := []domain.Item{{Name: "Tea", Amount: 2}, {Name: "Cake", Amount: 3}}
	contractOK(t, e.Record(contractOwner, key, 5, comment, items))
	if err := e.Record(contractOwner, key, 9, "Replacement", nil); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("duplicate error = %v, want ErrDuplicate", err)
	}
	if len(e.Expenses) != 1 {
		t.Fatalf("duplicate changed expense count to %d", len(e.Expenses))
	}
	x := e.Expenses[0]
	if x.Key != key || x.Amount != 5 || x.Comment != comment || len(x.Items) != 2 ||
		!maps.Equal(x.Shares, map[int]int64{1: 5}) {
		t.Fatalf("wrong stored expense: %#v", x)
	}
	contractOK(t, contractEvent(t).Record(contractOwner, key, 1_000_000_000_000, "At cap", nil))
}

func TestContractExactRubleAmounts(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  int64
	}{
		{"1", 100}, {"1,2", 120}, {"0.01", 1}, {"12.34", 1234}, {"10000000000.00", 1_000_000_000_000},
	} {
		if got, err := domain.ParseAmount(tt.input); err != nil || got != tt.want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", tt.input, got, err, tt.want)
		}
	}
	for _, input := range []string{"", "0", "-1", "1.001", "1.2,3", "1e2", "1 000", "10000000000.01", strings.Repeat("9", 32)} {
		if _, err := domain.ParseAmount(input); err == nil {
			t.Errorf("accepted invalid amount %q", input)
		}
	}
	for _, tt := range []struct {
		input int64
		want  string
	}{
		{0, "0.00"}, {1, "0.01"}, {-1, "-0.01"}, {-1234, "-12.34"}, {1_000_000_000_000, "10000000000.00"},
	} {
		if got := domain.FormatAmount(tt.input); got != tt.want {
			t.Errorf("FormatAmount(%d) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
