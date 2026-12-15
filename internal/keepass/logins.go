package keepass

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/tobischo/gokeepasslib/v3"
)

// Login is an entry offered for filling a web login form.
type Login struct {
	UUID     string `json:"uuid"`
	Title    string `json:"title"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
}

// ErrNoMatch means the entry exists but its URL does not match the page.
var ErrNoMatch = errors.New("entry does not match this site")

// PageOrigin validates a page URL for filling and returns it parsed. Only
// http and https pages with a host can be filled.
func PageOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid page URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("cannot fill on %q pages", u.Scheme)
	}
	return u, nil
}

// URLMatches reports whether an entry URL may be filled on page.
//
// The page host must equal the entry host or be a subdomain of it, so an
// entry for example.com fills login.example.com but never example.com.evil
// or evilexample.com. A non-default port on the entry must match exactly.
// An https entry never fills on an http page. Entry URLs without a scheme
// ("example.com") are treated as https. IP-address entries match exactly.
func URLMatches(entryURL string, page *url.URL) bool {
	entryURL = strings.TrimSpace(entryURL)
	if entryURL == "" || page == nil {
		return false
	}
	if !strings.Contains(entryURL, "://") {
		entryURL = "https://" + entryURL
	}
	e, err := url.Parse(entryURL)
	if err != nil || e.Hostname() == "" {
		return false
	}
	if e.Scheme != "http" && e.Scheme != "https" {
		return false
	}
	if e.Scheme == "https" && page.Scheme != "https" {
		return false
	}
	if e.Port() != "" && e.Port() != portOf(page) {
		return false
	}

	eh := strings.ToLower(strings.TrimSuffix(e.Hostname(), "."))
	ph := strings.ToLower(strings.TrimSuffix(page.Hostname(), "."))
	if eh == ph {
		return true
	}
	if net.ParseIP(eh) != nil || net.ParseIP(ph) != nil {
		return false
	}
	return strings.HasSuffix(ph, "."+eh)
}

func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "http" {
		return "80"
	}
	return "443"
}

// entryURLs returns the entry's URL plus KeePassXC-style additional URLs
// stored in KP2A_URL* custom fields.
func entryURLs(e *gokeepasslib.Entry) []string {
	var urls []string
	for _, v := range e.Values {
		if v.Key == "URL" || strings.HasPrefix(v.Key, "KP2A_URL") {
			urls = append(urls, v.Value.Content)
		}
	}
	return urls
}

func entryMatches(e *gokeepasslib.Entry, page *url.URL) bool {
	for _, u := range entryURLs(e) {
		if URLMatches(u, page) {
			return true
		}
	}
	return false
}

// walkLive calls fn for every entry outside the recycle bin.
func (m *Manager) walkLive(fn func(e *gokeepasslib.Entry)) {
	var recycleBin *gokeepasslib.UUID
	if meta := m.db.Content.Meta; meta != nil && meta.RecycleBinEnabled.Bool {
		recycleBin = &meta.RecycleBinUUID
	}
	var walk func(g *gokeepasslib.Group)
	walk = func(g *gokeepasslib.Group) {
		if recycleBin != nil && g.UUID.Compare(*recycleBin) {
			return
		}
		for i := range g.Entries {
			fn(&g.Entries[i])
		}
		for i := range g.Groups {
			walk(&g.Groups[i])
		}
	}
	for i := range m.db.Content.Root.Groups {
		walk(&m.db.Content.Root.Groups[i])
	}
}

// Logins lists entries whose URL matches page, without passwords.
func (m *Manager) Logins(page *url.URL) ([]Login, error) {
	if m.db == nil {
		return nil, errors.New("no database open")
	}
	logins := []Login{}
	m.walkLive(func(e *gokeepasslib.Entry) {
		if entryMatches(e, page) {
			logins = append(logins, Login{
				UUID:     uuidToString(e.UUID),
				Title:    e.GetTitle(),
				Username: valueContent(*e, "UserName", "User"),
			})
		}
	})
	return logins, nil
}

// Credential returns the entry with the given UUID, including its password,
// but only if its URL matches page.
func (m *Manager) Credential(page *url.URL, uuid string) (Login, error) {
	if m.db == nil {
		return Login{}, errors.New("no database open")
	}
	var found *gokeepasslib.Entry
	m.walkLive(func(e *gokeepasslib.Entry) {
		if found == nil && uuidToString(e.UUID) == strings.ToLower(uuid) {
			found = e
		}
	})
	if found == nil {
		return Login{}, fmt.Errorf("entry %s %w", uuid, ErrNotFound)
	}
	if !entryMatches(found, page) {
		return Login{}, ErrNoMatch
	}
	return Login{
		UUID:     uuidToString(found.UUID),
		Title:    found.GetTitle(),
		Username: valueContent(*found, "UserName", "User"),
		Password: valueContent(*found, "Password"),
	}, nil
}
