package keepass

import (
	"strings"
	"testing"
)

func TestGeneratePassword_Validation(t *testing.T) {
	if _, err := GeneratePassword(PasswordOptions{Length: 0, Lowercase: true}); err == nil {
		t.Error("expected error for zero length")
	}
	if _, err := GeneratePassword(PasswordOptions{Length: -5, Lowercase: true}); err == nil {
		t.Error("expected error for negative length")
	}
	if _, err := GeneratePassword(PasswordOptions{Length: 16}); err == nil {
		t.Error("expected error when no character classes are enabled")
	}
}

func TestGeneratePassword_SingleCharacterClass(t *testing.T) {
	cases := []struct {
		name    string
		opts    PasswordOptions
		allowed string
	}{
		{
			name:    "lowercase only",
			opts:    PasswordOptions{Length: 24, Lowercase: true},
			allowed: lowercaseChars,
		},
		{
			name:    "uppercase only",
			opts:    PasswordOptions{Length: 24, Uppercase: true},
			allowed: uppercaseChars,
		},
		{
			name:    "numbers only",
			opts:    PasswordOptions{Length: 24, Numbers: true},
			allowed: numberChars,
		},
		{
			name:    "symbols only",
			opts:    PasswordOptions{Length: 24, Symbols: true},
			allowed: symbolChars,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pwd, err := GeneratePassword(tc.opts)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(pwd) != tc.opts.Length {
				t.Fatalf("expected length %d, got %d", tc.opts.Length, len(pwd))
			}
			for i := 0; i < len(pwd); i++ {
				if !strings.ContainsRune(tc.allowed, rune(pwd[i])) {
					t.Errorf("character %q not in allowed set %q", pwd[i], tc.allowed)
				}
			}
		})
	}
}

func TestGeneratePassword_AllClassesGuaranteed(t *testing.T) {
	opts := PasswordOptions{
		Length:    12,
		Lowercase: true,
		Uppercase: true,
		Numbers:   true,
		Symbols:   true,
	}

	for iter := 0; iter < 50; iter++ {
		pwd, err := GeneratePassword(opts)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(pwd) != opts.Length {
			t.Fatalf("expected length %d, got %d", opts.Length, len(pwd))
		}
		if !strings.ContainsAny(pwd, lowercaseChars) {
			t.Errorf("password %q missing lowercase char", pwd)
		}
		if !strings.ContainsAny(pwd, uppercaseChars) {
			t.Errorf("password %q missing uppercase char", pwd)
		}
		if !strings.ContainsAny(pwd, numberChars) {
			t.Errorf("password %q missing number char", pwd)
		}
		if !strings.ContainsAny(pwd, symbolChars) {
			t.Errorf("password %q missing symbol char", pwd)
		}
	}
}

func TestGeneratePassword_ShorterThanEnabledClassCount(t *testing.T) {
	opts := PasswordOptions{
		Length:    2,
		Lowercase: true,
		Uppercase: true,
		Numbers:   true,
		Symbols:   true,
	}
	pwd, err := GeneratePassword(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pwd) != 2 {
		t.Fatalf("expected length 2, got %d", len(pwd))
	}
}

func TestGeneratePassword_Randomness(t *testing.T) {
	opts := PasswordOptions{
		Length:    20,
		Lowercase: true,
		Uppercase: true,
		Numbers:   true,
		Symbols:   true,
	}
	a, err := GeneratePassword(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, err := GeneratePassword(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a == b {
		t.Errorf("two generated 20-char passwords should not be identical: %q", a)
	}
}
