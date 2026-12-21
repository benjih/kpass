package keepass

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
	"github.com/tobischo/gokeepasslib/v3/wrappers"
)

const (
	otpField          = "otp"
	defaultTOTPPeriod = 30
	defaultTOTPDigits = 6
	defaultTOTPAlgo   = "SHA1"
	minTOTPDigits     = 6
	maxTOTPDigits     = 8
)

// totpConfig is a parsed TOTP secret and its generation parameters.
type totpConfig struct {
	Secret    []byte
	Period    int
	Digits    int
	Algorithm string
	Issuer    string
	Account   string
}

// TOTPCode is a generated authenticator code and how long it remains valid.
type TOTPCode struct {
	Code      string
	Remaining int
	Period    int
}

var (
	errNoTOTP      = errors.New("entry has no TOTP secret")
	errInvalidTOTP = errors.New("invalid TOTP secret")
)

// legacyTOTPFields are custom fields written by older KeePass OTP plugins.
var legacyTOTPFields = []string{
	otpField,
	"TOTP Seed",
	"TOTP Settings",
	"TimeOtp-Secret-Base32",
	"TimeOtp-Secret-Hex",
	"TimeOtp-Secret-Base64",
	"TimeOtp-Length",
	"TimeOtp-Period",
	"TimeOtp-Algorithm",
}

// ParseTOTPSecret accepts a raw Base32 seed or an otpauth://totp URI.
func ParseTOTPSecret(raw string) (totpConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return totpConfig{}, errInvalidTOTP
	}
	if strings.HasPrefix(strings.ToLower(raw), "otpauth://") {
		return parseOTPAuth(raw)
	}
	secret, err := decodeBase32(raw)
	if err != nil {
		return totpConfig{}, fmt.Errorf("%w: %v", errInvalidTOTP, err)
	}
	return totpConfig{
		Secret:    secret,
		Period:    defaultTOTPPeriod,
		Digits:    defaultTOTPDigits,
		Algorithm: defaultTOTPAlgo,
	}, nil
}

func parseOTPAuth(raw string) (totpConfig, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return totpConfig{}, fmt.Errorf("%w: %v", errInvalidTOTP, err)
	}
	if !strings.EqualFold(u.Scheme, "otpauth") {
		return totpConfig{}, errInvalidTOTP
	}
	if !strings.EqualFold(u.Host, "totp") {
		return totpConfig{}, fmt.Errorf("%w: only totp otpauth URIs are supported", errInvalidTOTP)
	}
	q := u.Query()
	secret, err := decodeBase32(q.Get("secret"))
	if err != nil {
		return totpConfig{}, fmt.Errorf("%w: %v", errInvalidTOTP, err)
	}
	cfg := totpConfig{
		Secret:    secret,
		Period:    defaultTOTPPeriod,
		Digits:    defaultTOTPDigits,
		Algorithm: defaultTOTPAlgo,
		Issuer:    q.Get("issuer"),
	}
	if p := q.Get("period"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 {
			return totpConfig{}, fmt.Errorf("%w: invalid period", errInvalidTOTP)
		}
		cfg.Period = n
	}
	if d := q.Get("digits"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < minTOTPDigits || n > maxTOTPDigits {
			return totpConfig{}, fmt.Errorf("%w: invalid digits", errInvalidTOTP)
		}
		cfg.Digits = n
	}
	if a := q.Get("algorithm"); a != "" {
		algo, err := normalizeAlgorithm(a)
		if err != nil {
			return totpConfig{}, err
		}
		cfg.Algorithm = algo
	}
	label := strings.TrimPrefix(u.Path, "/")
	if decoded, err := url.PathUnescape(label); err == nil {
		label = decoded
	}
	if issuer, account, ok := strings.Cut(label, ":"); ok {
		if cfg.Issuer == "" {
			cfg.Issuer = issuer
		}
		cfg.Account = account
	} else {
		cfg.Account = label
	}
	return cfg, nil
}

func parseKeeOtp(seed, settings string) (totpConfig, error) {
	cfg, err := ParseTOTPSecret(seed)
	if err != nil {
		return totpConfig{}, err
	}
	settings = strings.TrimSpace(settings)
	if settings == "" {
		return cfg, nil
	}
	periodPart, rest, _ := strings.Cut(settings, ";")
	if periodPart != "" {
		n, err := strconv.Atoi(periodPart)
		if err != nil || n <= 0 {
			return totpConfig{}, fmt.Errorf("%w: invalid TOTP Settings", errInvalidTOTP)
		}
		cfg.Period = n
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return cfg, nil
	}
	if strings.EqualFold(rest, "S") {
		return totpConfig{}, fmt.Errorf("%w: Steam TOTP is not supported", errInvalidTOTP)
	}
	digitsPart := rest
	if len(rest) > 1 && (rest[0] == 'S' || rest[0] == 's' || rest[0] == 'H' || rest[0] == 'h') {
		digitsPart = rest[1:]
	}
	n, err := strconv.Atoi(digitsPart)
	if err != nil || n < minTOTPDigits || n > maxTOTPDigits {
		return totpConfig{}, fmt.Errorf("%w: invalid TOTP Settings", errInvalidTOTP)
	}
	cfg.Digits = n
	return cfg, nil
}

func parseTimeOtp(entry gokeepasslib.Entry) (totpConfig, error) {
	seed := valueContent(entry, "TimeOtp-Secret-Base32")
	cfg, err := ParseTOTPSecret(seed)
	if err != nil {
		return totpConfig{}, err
	}
	if v := valueContent(entry, "TimeOtp-Period"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return totpConfig{}, fmt.Errorf("%w: invalid TimeOtp-Period", errInvalidTOTP)
		}
		cfg.Period = n
	}
	if v := valueContent(entry, "TimeOtp-Length"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < minTOTPDigits || n > maxTOTPDigits {
			return totpConfig{}, fmt.Errorf("%w: invalid TimeOtp-Length", errInvalidTOTP)
		}
		cfg.Digits = n
	}
	if v := valueContent(entry, "TimeOtp-Algorithm"); v != "" {
		algo, err := normalizeAlgorithm(v)
		if err != nil {
			return totpConfig{}, err
		}
		cfg.Algorithm = algo
	}
	return cfg, nil
}

func parseEntryTOTP(entry gokeepasslib.Entry) (totpConfig, string, bool) {
	if raw := valueContent(entry, otpField); raw != "" {
		cfg, err := ParseTOTPSecret(raw)
		return cfg, raw, err == nil
	}
	if seed := valueContent(entry, "TOTP Seed"); seed != "" {
		cfg, err := parseKeeOtp(seed, valueContent(entry, "TOTP Settings"))
		return cfg, seed, err == nil
	}
	if seed := valueContent(entry, "TimeOtp-Secret-Base32"); seed != "" {
		cfg, err := parseTimeOtp(entry)
		return cfg, seed, err == nil
	}
	return totpConfig{}, "", false
}

func (c totpConfig) otpauthURI() string {
	secret := strings.TrimRight(base32.StdEncoding.EncodeToString(c.Secret), "=")
	label := c.Account
	if c.Issuer != "" && c.Account != "" {
		label = c.Issuer + ":" + c.Account
	} else if c.Issuer != "" {
		label = c.Issuer
	}
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("period", strconv.Itoa(c.Period))
	q.Set("digits", strconv.Itoa(c.Digits))
	q.Set("algorithm", c.Algorithm)
	if c.Issuer != "" {
		q.Set("issuer", c.Issuer)
	}
	u := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + label, RawQuery: q.Encode()}
	return u.String()
}

func generateTOTP(cfg totpConfig, now time.Time) (TOTPCode, error) {
	if cfg.Period <= 0 || len(cfg.Secret) == 0 {
		return TOTPCode{}, errInvalidTOTP
	}
	counter := uint64(now.Unix()) / uint64(cfg.Period)
	code, err := hotp(cfg.Secret, counter, cfg.Digits, cfg.Algorithm)
	if err != nil {
		return TOTPCode{}, err
	}
	elapsed := int(now.Unix() % int64(cfg.Period))
	remaining := cfg.Period - elapsed
	if remaining == 0 {
		remaining = cfg.Period
	}
	return TOTPCode{Code: code, Remaining: remaining, Period: cfg.Period}, nil
}

func hotp(secret []byte, counter uint64, digits int, algorithm string) (string, error) {
	h, err := hmacHash(algorithm)
	if err != nil {
		return "", err
	}
	mac := hmac.New(h, secret)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, bin%mod), nil
}

func hmacHash(algorithm string) (func() hash.Hash, error) {
	switch algorithm {
	case "SHA1":
		return sha1.New, nil
	case "SHA256":
		return sha256.New, nil
	case "SHA512":
		return sha512.New, nil
	default:
		return nil, fmt.Errorf("%w: unsupported algorithm", errInvalidTOTP)
	}
}

func normalizeAlgorithm(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	s = strings.TrimPrefix(s, "HMAC")
	switch s {
	case "SHA1", "SHA256", "SHA512":
		return s, nil
	default:
		return "", fmt.Errorf("%w: unsupported algorithm", errInvalidTOTP)
	}
}

func decodeBase32(raw string) ([]byte, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.TrimRight(s, "=")
	if s == "" {
		return nil, errors.New("empty secret")
	}
	if pad := len(s) % 8; pad != 0 {
		s += strings.Repeat("=", 8-pad)
	}
	secret, err := base32.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(secret) == 0 {
		return nil, errors.New("empty secret")
	}
	return secret, nil
}

func setEntryTOTP(entry *gokeepasslib.Entry, raw, title, username string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		removeTOTPFields(entry)
		return nil
	}
	cfg, err := ParseTOTPSecret(raw)
	if err != nil {
		return err
	}
	if cfg.Account == "" {
		cfg.Account = username
	}
	if cfg.Issuer == "" {
		cfg.Issuer = title
	}
	stored := raw
	if !strings.HasPrefix(strings.ToLower(raw), "otpauth://") {
		stored = cfg.otpauthURI()
	}
	removeTOTPFields(entry)
	entry.Values = append(entry.Values, gokeepasslib.ValueData{
		Key: otpField,
		Value: gokeepasslib.V{
			Content:   stored,
			Protected: wrappers.NewBoolWrapper(true),
		},
	})
	return nil
}

func removeTOTPFields(entry *gokeepasslib.Entry) {
	kept := entry.Values[:0]
	for _, v := range entry.Values {
		if isTOTPField(v.Key) {
			continue
		}
		kept = append(kept, v)
	}
	entry.Values = kept
}

func isTOTPField(key string) bool {
	for _, name := range legacyTOTPFields {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}
