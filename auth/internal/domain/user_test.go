package domain

import "testing"

func TestValidateCredentials(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		email    string
		password string
		wantErr  bool
	}{
		{"valid", "user@example.com", "secret123", false},
		{"empty_email", "", "secret123", true},
		{"no_at_email", "userexample.com", "secret123", true},
		{"short_password", "user@example.com", "12345", true},
		{"empty_password", "user@example.com", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateCredentials(tc.email, tc.password)
			if tc.wantErr && err == nil {
				t.Errorf("ожидалась ошибка, а ее нет")
			}
			if !tc.wantErr && err != nil {
				t.Errorf("ошибки быть не должно, получили: %v", err)
			}
		})
	}
}
