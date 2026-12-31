package domain_test

import (
	"math"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestQuantityUnits(t *testing.T) {
	for _, tt := range []struct {
		name     string
		quantity int
		want     int
	}{
		{"legacy", 0, 1},
		{"explicit single", 1, 1},
		{"multiple", 6, 6},
		{"maximum", 1_000_000, 1_000_000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			item := domain.Item{Name: "Bottles", Amount: 41_994, Quantity: tt.quantity}
			if got := item.Units(); got != tt.want {
				t.Errorf("Units() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestQuantityPortion(t *testing.T) {
	for _, tt := range []struct {
		name         string
		amount       int64
		quantity     int
		keep         int
		wantAmount   int64
		wantQuantity int
	}{
		{"five of six bottles", 41_994, 6, 5, 34_995, 5},
		{"round down", 100, 3, 1, 33, 1},
		{"round up", 100, 3, 2, 67, 2},
		{"half rounds up to one", 1, 2, 1, 1, 1},
		{"maximum amount and quantity", 1_000_000_000_000, 1_000_000, 999_999, 999_999_000_000, 999_999},
		{"large amount just below half", 999_999_999_999, 1_000_000, 500_001, 500_000_999_999, 500_001},
		{"full counted line", 41_994, 6, 6, 41_994, 6},
		{"full legacy line", 41_994, 0, 1, 41_994, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original := domain.Item{Name: "Bottles", Amount: tt.amount, Quantity: tt.quantity}
			item := original
			got, err := item.Portion(tt.keep)
			if err != nil {
				t.Fatalf("Portion(%d): %v", tt.keep, err)
			}
			want := domain.Item{Name: original.Name, Amount: tt.wantAmount, Quantity: tt.wantQuantity}
			if got != want {
				t.Errorf("Portion(%d) = %+v, want %+v", tt.keep, got, want)
			}
			if item != original {
				t.Errorf("Portion(%d) changed source to %+v, want %+v", tt.keep, item, original)
			}
		})
	}
}

func TestQuantityPortionRejectsInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		name     string
		amount   int64
		quantity int
		keep     int
	}{
		{"negative quantity", 100, -1, 1},
		{"quantity above limit", 100, 1_000_001, 1_000_001},
		{"negative keep", 100, 2, -1},
		{"zero keep", 100, 2, 0},
		{"keep exceeds units", 100, 2, 3},
		{"keep exceeds legacy units", 100, 0, 2},
		{"portion rounds to zero", 1, 3, 1},
		{"zero total", 0, 2, 2},
		{"negative total", -1, 2, 2},
		{"total above limit", 1_000_000_000_001, 1, 1},
		{"total that would overflow multiplication", math.MaxInt64, 3, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original := domain.Item{Name: "Bottles", Amount: tt.amount, Quantity: tt.quantity}
			item := original
			if got, err := item.Portion(tt.keep); err == nil {
				t.Errorf("Portion(%d) = %+v, want error", tt.keep, got)
			}
			if item != original {
				t.Errorf("Portion(%d) changed source to %+v, want %+v", tt.keep, item, original)
			}
		})
	}
}

func TestQuantityRecordValidatesItemCounts(t *testing.T) {
	for _, tt := range []struct {
		name     string
		quantity int
		wantErr  bool
	}{
		{"legacy", 0, false},
		{"maximum", 1_000_000, false},
		{"negative", -1, true},
		{"above maximum", 1_000_001, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			const owner int64 = 1
			event, err := domain.NewEvent("00000000-0000-4000-8000-000000000001", "Groceries", owner, "Owner")
			if err != nil {
				t.Fatalf("NewEvent: %v", err)
			}
			items := []domain.Item{
				{Name: "Bread", Amount: 100, Quantity: 1},
				{Name: "Bottles", Amount: 41_994, Quantity: tt.quantity},
			}
			before := len(event.Expenses)
			err = event.Record(owner, "receipt-1", 42_094, "Groceries", items)
			if (err != nil) != tt.wantErr {
				t.Errorf("Record with quantity %d: error = %v, want error: %t", tt.quantity, err, tt.wantErr)
			}
			want := before
			if !tt.wantErr {
				want++
			}
			if got := len(event.Expenses); got != want {
				t.Errorf("len(Expenses) = %d after Record, want %d", got, want)
			}
		})
	}
}
