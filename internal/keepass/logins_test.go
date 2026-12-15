package keepass

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/tobischo/gokeepasslib/v3"
	"github.com/tobischo/gokeepasslib/v3/wrappers"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := PageOrigin(s)
	if err != nil {
		t.Fatalf("PageOrigin(%q): %v", s, err)
	}
	return u
}

func TestPageOrigin(t *testing.T) {
	for _, ok := range []string{"https://example.com/login", "http://localhost:8080/"} {
		if _, err := PageOrigin(ok); err != nil {
			t.Errorf("PageOrigin(%q) error: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "file:///etc/passwd", "chrome://settings", "javascript:alert(1)", "https://", "::"} {
		if _, err := PageOrigin(bad); err == nil {
			t.Errorf("PageOrigin(%q) accepted", bad)
		}
	}
}

func TestURLMatches(t *testing.T) {
	tests := []struct {
		entry, page string
		want        bool
	}{
		{"https://example.com", "https://example.com/login", true},
		{"https://example.com/some/path", "https://example.com/other", true},
		{"example.com", "https://example.com/", true},
		{"EXAMPLE.com", "https://example.COM/", true},
		{"https://example.com", "https://login.example.com/", true},
		{"https://example.com", "https://a.b.example.com/", true},
		{"https://login.example.com", "https://example.com/", false},
		{"https://example.com", "https://example.com.evil.net/", false},
		{"https://example.com", "https://evilexample.com/", false},
		{"https://example.com", "http://example.com/", false}, // no https → http downgrade
		{"http://example.com", "https://example.com/", true},
		{"http://example.com", "http://example.com/", true},
		{"https://example.com:8443", "https://example.com:8443/", true},
		{"https://example.com:8443", "https://example.com/", false},
		{"https://example.com:443", "https://example.com/", true},
		{"http://192.168.1.1", "http://192.168.1.1/", true},
		{"http://1.1", "http://192.168.1.1/", false},
		{"", "https://example.com/", false},
		{"ftp://example.com", "https://example.com/", false},
		{"https://example.com.", "https://example.com/", true},
	}
	for _, tt := range tests {
		if got := URLMatches(tt.entry, mustURL(t, tt.page)); got != tt.want {
			t.Errorf("URLMatches(%q, %q) = %v, want %v", tt.entry, tt.page, got, tt.want)
		}
	}
}

func writeLoginsDB(t *testing.T) (*Manager, map[string]string) {
	t.Helper()
	db := gokeepasslib.NewDatabase()
	db.Credentials = gokeepasslib.NewPasswordCredentials("pw")

	mk := func(title, user, pass, u string, extra ...string) gokeepasslib.Entry {
		e := gokeepasslib.NewEntry()
		e.Values = []gokeepasslib.ValueData{
			{Key: "Title", Value: gokeepasslib.V{Content: title}},
			{Key: "UserName", Value: gokeepasslib.V{Content: user}},
			{Key: "Password", Value: gokeepasslib.V{Content: pass, Protected: wrappers.NewBoolWrapper(true)}},
			{Key: "URL", Value: gokeepasslib.V{Content: u}},
		}
		for i := 0; i+1 < len(extra); i += 2 {
			e.Values = append(e.Values, gokeepasslib.ValueData{Key: extra[i], Value: gokeepasslib.V{Content: extra[i+1]}})
		}
		return e
	}
	gh := mk("GitHub", "octo", "gh-pass", "https://github.com")
	gh2 := mk("GitHub work", "octo-work", "gh-work", "github.com")
	bank := mk("Bank", "me", "bank-pass", "https://bank.example")
	multi := mk("SSO", "sso-user", "sso-pass", "https://sso.example", "KP2A_URL_1", "https://intranet.example")
	deleted := mk("Old GitHub", "old", "old-pass", "https://github.com")

	g := gokeepasslib.NewGroup()
	g.Name = "Root"
	g.Entries = []gokeepasslib.Entry{gh, gh2, bank, multi}
	bin := gokeepasslib.NewGroup()
	bin.Name = "Recycle Bin"
	bin.Entries = []gokeepasslib.Entry{deleted}
	g.Groups = []gokeepasslib.Group{bin}
	db.Content.Root.Groups = []gokeepasslib.Group{g}
	db.Content.Meta.RecycleBinEnabled = wrappers.NewBoolWrapper(true)
	db.Content.Meta.RecycleBinUUID = bin.UUID

	path := filepath.Join(t.TempDir(), "logins.kdbx")
	db.LockProtectedEntries()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := gokeepasslib.NewEncoder(f).Encode(db); err != nil {
		t.Fatal(err)
	}
	f.Close()
	m := NewManager()
	if !m.Open(path, "pw") {
		t.Fatal(m.LastError())
	}
	return m, map[string]string{
		"gh": uuidToString(gh.UUID), "bank": uuidToString(bank.UUID),
		"sso": uuidToString(multi.UUID), "deleted": uuidToString(deleted.UUID),
	}
}

func TestLogins(t *testing.T) {
	m, _ := writeLoginsDB(t)

	logins, err := m.Logins(mustURL(t, "https://github.com/login"))
	if err != nil {
		t.Fatal(err)
	}
	if len(logins) != 2 {
		t.Fatalf("got %d logins, want 2 (recycle bin excluded): %+v", len(logins), logins)
	}
	for _, l := range logins {
		if l.Password != "" {
			t.Errorf("Logins leaked a password for %s", l.Title)
		}
	}

	if logins, _ := m.Logins(mustURL(t, "https://intranet.example/")); len(logins) != 1 || logins[0].Title != "SSO" {
		t.Errorf("KP2A_URL match: %+v", logins)
	}
	if logins, _ := m.Logins(mustURL(t, "https://nothing.example/")); len(logins) != 0 {
		t.Errorf("unexpected logins: %+v", logins)
	}
}

func TestCredential(t *testing.T) {
	m, ids := writeLoginsDB(t)

	l, err := m.Credential(mustURL(t, "https://github.com/"), ids["gh"])
	if err != nil || l.Password != "gh-pass" || l.Username != "octo" {
		t.Fatalf("Credential = %+v, %v", l, err)
	}
	// Asking for the bank's password from GitHub must fail.
	if _, err := m.Credential(mustURL(t, "https://github.com/"), ids["bank"]); !errors.Is(err, ErrNoMatch) {
		t.Errorf("cross-site Credential error = %v, want ErrNoMatch", err)
	}
	if _, err := m.Credential(mustURL(t, "https://github.com/"), ids["deleted"]); !errors.Is(err, ErrNotFound) {
		t.Errorf("recycle bin Credential error = %v, want ErrNotFound", err)
	}
	if _, err := m.Credential(mustURL(t, "https://github.com/"), "00000000000000000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown uuid error = %v", err)
	}
}
