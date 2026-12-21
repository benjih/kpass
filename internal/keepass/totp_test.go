package keepass

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
)

func TestGenerateTOTPRFC6238(t *testing.T) {
	sha1Secret := []byte("12345678901234567890")
	sha256Secret := []byte("12345678901234567890123456789012")
	sha512Secret := []byte("1234567890123456789012345678901234567890123456789012345678901234")

	tests := []struct {
		unix      int64
		algorithm string
		secret    []byte
		want      string
	}{
		{59, "SHA1", sha1Secret, "94287082"},
		{59, "SHA256", sha256Secret, "46119246"},
		{59, "SHA512", sha512Secret, "90693936"},
		{1111111109, "SHA1", sha1Secret, "07081804"},
		{1111111109, "SHA256", sha256Secret, "68084774"},
		{1111111109, "SHA512", sha512Secret, "25091201"},
		{1111111111, "SHA1", sha1Secret, "14050471"},
		{1234567890, "SHA1", sha1Secret, "89005924"},
		{2000000000, "SHA1", sha1Secret, "69279037"},
		{20000000000, "SHA1", sha1Secret, "65353130"},
	}
	for _, tt := range tests {
		cfg := totpConfig{Secret: tt.secret, Period: 30, Digits: 8, Algorithm: tt.algorithm}
		got, err := generateTOTP(cfg, time.Unix(tt.unix, 0).UTC())
		if err != nil {
			t.Fatalf("generateTOTP(%d, %s): %v", tt.unix, tt.algorithm, err)
		}
		if got.Code != tt.want {
			t.Errorf("generateTOTP(%d, %s) = %s, want %s", tt.unix, tt.algorithm, got.Code, tt.want)
		}
		if got.Period != 30 {
			t.Errorf("period = %d, want 30", got.Period)
		}
	}
}

func TestGenerateTOTPRemaining(t *testing.T) {
	cfg := totpConfig{Secret: []byte("12345678901234567890"), Period: 30, Digits: 6, Algorithm: "SHA1"}
	got, err := generateTOTP(cfg, time.Unix(59, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if got.Remaining != 1 {
		t.Errorf("remaining at t=59: %d, want 1", got.Remaining)
	}
	got, err = generateTOTP(cfg, time.Unix(60, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if got.Remaining != 30 {
		t.Errorf("remaining at t=60: %d, want 30", got.Remaining)
	}
}

func TestParseTOTPSecret(t *testing.T) {
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	secret = strings.TrimRight(secret, "=")

	cfg, err := ParseTOTPSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Period != 30 || cfg.Digits != 6 || cfg.Algorithm != "SHA1" {
		t.Errorf("defaults = %+v", cfg)
	}

	spaced := secret[:4] + " " + secret[4:]
	if _, err := ParseTOTPSecret(spaced); err != nil {
		t.Errorf("spaced secret: %v", err)
	}

	uri := "otpauth://totp/ACME:alice?secret=" + secret + "&issuer=ACME&period=45&digits=8&algorithm=SHA256"
	cfg, err = ParseTOTPSecret(uri)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Period != 45 || cfg.Digits != 8 || cfg.Algorithm != "SHA256" || cfg.Issuer != "ACME" || cfg.Account != "alice" {
		t.Errorf("otpauth parse = %+v", cfg)
	}

	if _, err := ParseTOTPSecret("otpauth://hotp/ACME?secret=" + secret + "&counter=1"); err == nil {
		t.Error("expected HOTP URI to fail")
	}
	if _, err := ParseTOTPSecret("not-a-secret!!!"); err == nil {
		t.Error("expected invalid secret to fail")
	}
}

func TestParseEntryTOTPFormats(t *testing.T) {
	secret := strings.TrimRight(base32.StdEncoding.EncodeToString([]byte("12345678901234567890")), "=")

	otpEntry := makeEntry("otp", "otpauth://totp/GitHub:alice?secret="+secret+"&period=30&digits=6")
	cfg, raw, ok := parseEntryTOTP(otpEntry)
	if !ok || raw == "" || cfg.Digits != 6 {
		t.Fatalf("otp field: ok=%v raw=%q cfg=%+v", ok, raw, cfg)
	}

	keeOtp := makeEntry("TOTP Seed", secret, "TOTP Settings", "45;8")
	cfg, _, ok = parseEntryTOTP(keeOtp)
	if !ok || cfg.Period != 45 || cfg.Digits != 8 {
		t.Fatalf("KeeOtp fields: ok=%v cfg=%+v", ok, cfg)
	}

	timeOtp := makeEntry(
		"TimeOtp-Secret-Base32", secret,
		"TimeOtp-Length", "7",
		"TimeOtp-Period", "60",
		"TimeOtp-Algorithm", "HMAC-SHA-512",
	)
	cfg, _, ok = parseEntryTOTP(timeOtp)
	if !ok || cfg.Period != 60 || cfg.Digits != 7 || cfg.Algorithm != "SHA512" {
		t.Fatalf("TimeOtp fields: ok=%v cfg=%+v", ok, cfg)
	}
}

func TestSetEntryTOTPWritesProtectedOTPField(t *testing.T) {
	entry := gokeepasslib.NewEntry()
	entry.Values = []gokeepasslib.ValueData{
		{Key: "Title", Value: gokeepasslib.V{Content: "GitHub"}},
		{Key: "TOTP Seed", Value: gokeepasslib.V{Content: "OLDSEED"}},
	}
	secret := strings.TrimRight(base32.StdEncoding.EncodeToString([]byte("12345678901234567890")), "=")
	if err := setEntryTOTP(&entry, secret, "GitHub", "alice"); err != nil {
		t.Fatal(err)
	}
	if valueContent(entry, "TOTP Seed") != "" {
		t.Error("legacy TOTP Seed was not removed")
	}
	stored := valueContent(entry, "otp")
	if !strings.HasPrefix(stored, "otpauth://totp/") {
		t.Fatalf("stored otp = %q", stored)
	}
	v := entry.Get("otp")
	if v == nil || !v.Value.Protected.Bool {
		t.Error("otp field should be protected")
	}
	if err := setEntryTOTP(&entry, "", "GitHub", "alice"); err != nil {
		t.Fatal(err)
	}
	if valueContent(entry, "otp") != "" {
		t.Error("clearing TOTP left an otp field")
	}
}
