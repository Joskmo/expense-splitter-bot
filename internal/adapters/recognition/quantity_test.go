package receipt

import (
	"fmt"
	"testing"
)

func TestJSONItemsQuantity(t *testing.T) {
	const name = "Вода ЭДЕЛЬВЕЙС"
	const amount = 41994
	for _, tc := range []struct {
		name   string
		fields string
		want   int
	}{
		{name: "integer", fields: `,"quantity":6`, want: 6},
		{name: "decimal", fields: `,"quantity":6.000`, want: 6},
		{name: "quoted decimal", fields: `,"quantity":"6.000"`, want: 6},
		{name: "minimum count", fields: `,"quantity":2`, want: 2},
		{name: "maximum count", fields: `,"quantity":1000000`, want: 1_000_000},
		{name: "fractional weight", fields: `,"quantity":1.25`},
		{name: "fraction near an integer", fields: `,"quantity":6.000000000000000001`},
		{name: "known weighted sale", fields: `,"quantity":6.000,"measureOfQuantity":11`},
		{name: "single", fields: `,"quantity":1`},
		{name: "zero", fields: `,"quantity":0`},
		{name: "negative", fields: `,"quantity":-6`},
		{name: "invalid", fields: `,"quantity":"six"`},
		{name: "null", fields: `,"quantity":null`},
		{name: "above maximum", fields: `,"quantity":1000001`},
		{name: "huge", fields: `,"quantity":18446744073709551622`},
		{name: "absent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := fmt.Sprintf(`{"totalSum":%d,"items":[{"name":%q,"sum":%d%s,"price":6999}]}`, amount, name, amount, tc.fields)

			items, _ := jsonItems(raw)
			if len(items) != 1 {
				t.Fatalf("jsonItems returned %d items, want 1", len(items))
			}
			item := items[0]
			var gotAmount int64 = item.Amount
			if item.Name != name || gotAmount != amount {
				t.Errorf("line = (%q, %d), want (%q, %d)", item.Name, gotAmount, name, amount)
			}
			var quantity int = item.Quantity
			if tc.want == 0 {
				if quantity != 0 && quantity != 1 {
					t.Errorf("Quantity = %d, want single-item fallback (0 or 1)", quantity)
				}
			} else if quantity != tc.want {
				t.Errorf("Quantity = %d, want %d", quantity, tc.want)
			}
		})
	}
}
