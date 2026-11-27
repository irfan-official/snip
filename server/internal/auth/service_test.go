package auth

import "testing"

func TestNormalizeEmail(t *testing.T) {
	got, err := NormalizeEmail("  IRFAN@example.com ")
	if err != nil {
		t.Fatalf("NormalizeEmail returned an error: %v", err)
	}
	if got != "irfan@example.com" {
		t.Fatalf("NormalizeEmail = %q, want %q", got, "irfan@example.com")
	}

	for _, invalid := range []string{"not-an-email", "Name <person@example.com>", "a@b.com\r\nBcc: other@example.com"} {
		if _, err := NormalizeEmail(invalid); err == nil {
			t.Errorf("NormalizeEmail(%q) succeeded, want an error", invalid)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short"); err == nil {
		t.Fatal("short password was accepted")
	}
	if err := ValidatePassword("correct-horse-battery"); err != nil {
		t.Fatalf("valid password was rejected: %v", err)
	}
}

func TestIsSixDigitCode(t *testing.T) {
	for _, test := range []struct {
		value string
		valid bool
	}{
		{value: "001234", valid: true},
		{value: "12345", valid: false},
		{value: "1234567", valid: false},
		{value: "12a456", valid: false},
	} {
		if got := isSixDigitCode(test.value); got != test.valid {
			t.Errorf("isSixDigitCode(%q) = %t, want %t", test.value, got, test.valid)
		}
	}
}
