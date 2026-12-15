package keepass

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tobischo/gokeepasslib/v3"
	"github.com/tobischo/gokeepasslib/v3/wrappers"
)

func TestParseRef(t *testing.T) {
	tests := []struct {
		in      string
		want    Ref
		wantErr bool
	}{
		{in: "kp://Work/Stripe/password", want: Ref{Groups: []string{"Work"}, Title: "Stripe", Field: "password"}},
		{in: "kp://Stripe/API Key", want: Ref{Groups: []string{}, Title: "Stripe", Field: "API Key"}},
		{in: "kp://Root/Work/Infra/DB/password", want: Ref{Groups: []string{"Root", "Work", "Infra"}, Title: "DB", Field: "password"}},
		{in: "kp://Work/a%2Fb/username", want: Ref{Groups: []string{"Work"}, Title: "a/b", Field: "username"}},
		{in: "kp://uuid:0123456789ABCDEF0123456789abcdef/password", want: Ref{UUID: "0123456789abcdef0123456789abcdef", Field: "password"}},
		{in: "  kp://A/b  ", want: Ref{Groups: []string{}, Title: "A", Field: "b"}},
		{in: "op://A/b", wantErr: true},
		{in: "kp://onlyone", wantErr: true},
		{in: "kp://A//b", wantErr: true},
		{in: "kp://A/b/", wantErr: true},
		{in: "kp://uuid:abc/password", wantErr: true},
		{in: "kp://A/%zz", wantErr: true},
	}
	for _, tt := range tests {
		got, err := ParseRef(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ParseRef(%q) = %+v, want error", tt.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseRef(%q) error: %v", tt.in, err)
			continue
		}
		if got.Title != tt.want.Title || got.Field != tt.want.Field || got.UUID != tt.want.UUID ||
			strings.Join(got.Groups, "|") != strings.Join(tt.want.Groups, "|") {
			t.Errorf("ParseRef(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestRefStringRoundTrip(t *testing.T) {
	for _, s := range []string{
		"kp://Work/Stripe/password",
		"kp://Stripe/API Key",
		"kp://Work/a%2Fb/username",
		"kp://uuid:0123456789abcdef0123456789abcdef/password",
	} {
		ref, err := ParseRef(s)
		if err != nil {
			t.Fatalf("ParseRef(%q): %v", s, err)
		}
		if got := ref.String(); got != s {
			t.Errorf("String() = %q, want %q", got, s)
		}
	}
}

func entryWith(pairs ...string) gokeepasslib.Entry {
	e := gokeepasslib.NewEntry()
	for i := 0; i+1 < len(pairs); i += 2 {
		v := gokeepasslib.ValueData{Key: pairs[i], Value: gokeepasslib.V{Content: pairs[i+1]}}
		if pairs[i] == "Password" {
			v.Value.Protected = wrappers.NewBoolWrapper(true)
		}
		e.Values = append(e.Values, v)
	}
	return e
}

// writeRefTestDB builds Root/{Work/{Stripe, DB}, Personal/{Stripe, Email}, Recycle Bin/{Email}}
// and returns an opened Manager plus the UUID of Work/Stripe.
func writeRefTestDB(t *testing.T) (*Manager, string) {
	t.Helper()
	db := gokeepasslib.NewDatabase()
	db.Credentials = gokeepasslib.NewPasswordCredentials("pw")

	workStripe := entryWith("Title", "Stripe", "UserName", "work@example.com", "Password", "sk_work", "API Key", "key_work")
	work := gokeepasslib.NewGroup()
	work.Name = "Work"
	work.Entries = []gokeepasslib.Entry{workStripe, entryWith("Title", "DB", "Password", "dbpass", "URL", "postgres://db")}

	personal := gokeepasslib.NewGroup()
	personal.Name = "Personal"
	personal.Entries = []gokeepasslib.Entry{
		entryWith("Title", "Stripe", "Password", "sk_personal"),
		entryWith("Title", "Email", "Password", "mailpass", "Notes", "line1\nline2"),
	}

	bin := gokeepasslib.NewGroup()
	bin.Name = "Recycle Bin"
	bin.Entries = []gokeepasslib.Entry{entryWith("Title", "Email", "Password", "deleted")}

	root := gokeepasslib.NewGroup()
	root.Name = "Root"
	root.Groups = []gokeepasslib.Group{work, personal, bin}
	db.Content.Root.Groups = []gokeepasslib.Group{root}
	db.Content.Meta.RecycleBinEnabled = wrappers.NewBoolWrapper(true)
	db.Content.Meta.RecycleBinUUID = bin.UUID

	path := filepath.Join(t.TempDir(), "refs.kdbx")
	if err := db.LockProtectedEntries(); err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("Open: %s", m.LastError())
	}
	return m, uuidToString(workStripe.UUID)
}

func TestResolve(t *testing.T) {
	m, stripeUUID := writeRefTestDB(t)

	tests := []struct {
		ref     string
		want    string
		wantErr string
	}{
		{ref: "kp://Work/Stripe/password", want: "sk_work"},
		{ref: "kp://Root/Work/Stripe/password", want: "sk_work"},
		{ref: "kp://Personal/Stripe/password", want: "sk_personal"},
		{ref: "kp://Work/Stripe/username", want: "work@example.com"},
		{ref: "kp://Work/Stripe/UserName", want: "work@example.com"},
		{ref: "kp://Work/Stripe/API Key", want: "key_work"},
		{ref: "kp://Work/Stripe/api key", want: "key_work"},
		{ref: "kp://DB/url", want: "postgres://db"},
		{ref: "kp://Work/DB/title", want: "DB"},
		{ref: "kp://Email/notes", want: "line1\nline2"}, // recycle bin copy ignored
		{ref: "kp://uuid:" + stripeUUID + "/password", want: "sk_work"},
		{ref: "kp://Stripe/password", wantErr: "matches 2 entries"},
		{ref: "kp://Nope/password", wantErr: "not found"},
		{ref: "kp://Work/Stripe/missing", wantErr: "not found"},
		{ref: "kp://Other/Stripe/password", wantErr: "not found"},
		{ref: "kp://Recycle Bin/Email/password", wantErr: "not found"},
	}
	for _, tt := range tests {
		ref, err := ParseRef(tt.ref)
		if err != nil {
			t.Fatalf("ParseRef(%q): %v", tt.ref, err)
		}
		got, err := m.Resolve(ref)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Resolve(%q) = %q, %v; want error containing %q", tt.ref, got, err, tt.wantErr)
			}
			if tt.wantErr == "not found" && !errors.Is(err, ErrNotFound) {
				t.Errorf("Resolve(%q) error %v is not ErrNotFound", tt.ref, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", tt.ref, got, err, tt.want)
		}
	}
}

func TestResolveNoDatabase(t *testing.T) {
	if _, err := NewManager().Resolve(Ref{Title: "x", Field: "password"}); err == nil {
		t.Fatal("expected error with no database open")
	}
}
