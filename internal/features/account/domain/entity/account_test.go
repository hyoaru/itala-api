package entity

import (
	"errors"
	"testing"
)

func TestNormalizeName(t *testing.T) {
	tests := map[string]string{
		"  Cash  ": "cash",
		"SAVINGS":  "savings",
		"Ｃａｓｈ":     "cash",
	}

	for input, want := range tests {
		if got := NormalizeName(input); got != want {
			t.Errorf("NormalizeName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseAccountType(t *testing.T) {
	t.Run("accepts lowercase values", func(t *testing.T) {
		for _, value := range []string{"asset", "liability", "income", "expense"} {
			if _, err := ParseAccountType(value); err != nil {
				t.Errorf("ParseAccountType(%q): %v", value, err)
			}
		}
	})

	t.Run("rejects unknown value", func(t *testing.T) {
		_, err := ParseAccountType("ASSET")
		if !errors.Is(err, ErrInvalidAccountType) {
			t.Errorf("got %v, want %v", err, ErrInvalidAccountType)
		}
	})
}
