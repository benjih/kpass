package keepass

import (
	"crypto/rand"
	"errors"
	"math/big"
)

const (
	lowercaseChars = "abcdefghijklmnopqrstuvwxyz"
	uppercaseChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	numberChars    = "0123456789"
	symbolChars    = "!@#$%^&*()-_=+[]{}|;:,.<>?"
)

// PasswordOptions configures character classes and length for GeneratePassword.
type PasswordOptions struct {
	Length    int
	Lowercase bool
	Uppercase bool
	Numbers   bool
	Symbols   bool
}

// GeneratePassword returns a cryptographically random password matching opts.
// When Length is at least the number of enabled character classes, at least one
// character from each enabled class is guaranteed to appear in the result.
func GeneratePassword(opts PasswordOptions) (string, error) {
	if opts.Length <= 0 {
		return "", errors.New("password length must be positive")
	}

	var sets []string
	if opts.Lowercase {
		sets = append(sets, lowercaseChars)
	}
	if opts.Uppercase {
		sets = append(sets, uppercaseChars)
	}
	if opts.Numbers {
		sets = append(sets, numberChars)
	}
	if opts.Symbols {
		sets = append(sets, symbolChars)
	}
	if len(sets) == 0 {
		return "", errors.New("at least one character type must be selected")
	}

	var pool []byte
	for _, s := range sets {
		pool = append(pool, s...)
	}

	result := make([]byte, 0, opts.Length)

	if opts.Length >= len(sets) {
		for _, s := range sets {
			c, err := randomByte(s)
			if err != nil {
				return "", err
			}
			result = append(result, c)
		}
	}

	for len(result) < opts.Length {
		c, err := randomByte(string(pool))
		if err != nil {
			return "", err
		}
		result = append(result, c)
	}

	// Fisher-Yates shuffle using crypto/rand so guaranteed characters are
	// uniformly distributed across all positions.
	for i := len(result) - 1; i > 0; i-- {
		j, err := randomInt(i + 1)
		if err != nil {
			return "", err
		}
		result[i], result[j] = result[j], result[i]
	}

	return string(result), nil
}

func randomByte(chars string) (byte, error) {
	idx, err := randomInt(len(chars))
	if err != nil {
		return 0, err
	}
	return chars[idx], nil
}

func randomInt(max int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}
