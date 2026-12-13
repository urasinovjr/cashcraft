package domain

import "testing"

func TestTransactionValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tx      Transaction
		wantErr bool
	}{
		{"valid", Transaction{Amount: 500, Category: "еда", Date: "2026-11-01"}, false},
		{"zero_amount", Transaction{Amount: 0, Category: "еда", Date: "2026-11-01"}, true},
		{"negative_amount", Transaction{Amount: -100, Category: "еда", Date: "2026-11-01"}, true},
		{"empty_category", Transaction{Amount: 500, Category: "", Date: "2026-11-01"}, true},
		{"empty_date", Transaction{Amount: 500, Category: "еда", Date: ""}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.tx.Validate()
			if tc.wantErr && err == nil {
				t.Errorf("ожидалась ошибка, а ее нет")
			}
			if !tc.wantErr && err != nil {
				t.Errorf("ошибки быть не должно, получили: %v", err)
			}
		})
	}
}

func TestBudgetValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		b       Budget
		wantErr bool
	}{
		{"valid", Budget{Category: "еда", Limit: 5000}, false},
		{"zero_limit", Budget{Category: "еда", Limit: 0}, true},
		{"negative_limit", Budget{Category: "еда", Limit: -10}, true},
		{"empty_category", Budget{Category: "", Limit: 5000}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.b.Validate()
			if tc.wantErr && err == nil {
				t.Errorf("ожидалась ошибка, а ее нет")
			}
			if !tc.wantErr && err != nil {
				t.Errorf("ошибки быть не должно, получили: %v", err)
			}
		})
	}
}
