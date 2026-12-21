package keepass

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
)

// RefScheme prefixes every secret reference, e.g. kpass://Work/Stripe/password.
const RefScheme = "kpass://"

const uuidPrefix = "uuid:"

// Ref identifies a single field of a single entry.
//
// Text form:
//
//	kpass://[group/...]/<entry title>/<field>
//	kpass://uuid:<32 hex chars>/<field>
//
// Group segments are matched against the entry's group path, with or without
// the database's top-level group (usually "Root"). With no group segments the
// title is looked up across the whole database. Segments are percent-decoded,
// so a literal slash in a title is written %2F.
type Ref struct {
	Groups []string
	Title  string
	UUID   string
	Field  string
}

// ErrNotFound is returned (wrapped) when a reference matches no entry or field.
var ErrNotFound = errors.New("not found")

// ParseRef parses the text form of a reference.
func ParseRef(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, RefScheme) {
		return Ref{}, fmt.Errorf("invalid reference %q: must start with %s", s, RefScheme)
	}
	raw := strings.Split(strings.TrimPrefix(s, RefScheme), "/")
	segs := make([]string, len(raw))
	for i, r := range raw {
		seg, err := url.PathUnescape(r)
		if err != nil {
			return Ref{}, fmt.Errorf("invalid reference %q: %v", s, err)
		}
		if seg == "" {
			return Ref{}, fmt.Errorf("invalid reference %q: empty path segment", s)
		}
		segs[i] = seg
	}
	if len(segs) < 2 {
		return Ref{}, fmt.Errorf("invalid reference %q: want %s[group/]entry/field", s, RefScheme)
	}

	ref := Ref{Field: segs[len(segs)-1]}
	if len(segs) == 2 && strings.HasPrefix(segs[0], uuidPrefix) {
		ref.UUID = strings.ToLower(strings.TrimPrefix(segs[0], uuidPrefix))
		if len(ref.UUID) != 32 {
			return Ref{}, fmt.Errorf("invalid reference %q: uuid must be 32 hex characters", s)
		}
		return ref, nil
	}
	ref.Title = segs[len(segs)-2]
	ref.Groups = segs[:len(segs)-2]
	return ref, nil
}

func (r Ref) String() string {
	var parts []string
	if r.UUID != "" {
		parts = []string{uuidPrefix + r.UUID}
	} else {
		parts = append(slices.Clone(r.Groups), r.Title)
	}
	parts = append(parts, r.Field)
	for i, p := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(p), "%20", " ")
	}
	return RefScheme + strings.Join(parts, "/")
}

// fieldAliases maps lower-case friendly field names to KeePass value keys.
var fieldAliases = map[string][]string{
	"title":    {"Title"},
	"username": {"UserName", "User"},
	"password": {"Password"},
	"url":      {"URL"},
	"notes":    {"Notes"},
	"totp":     {"totp"},
}

// Resolve returns the value of the field ref points at. It fails if the
// reference matches no entry, more than one entry, or a missing field.
// Entries in the recycle bin are ignored.
func (m *Manager) Resolve(ref Ref) (string, error) {
	if m.db == nil {
		return "", errors.New("no database open")
	}

	var matches []*gokeepasslib.Entry
	var recycleBin *gokeepasslib.UUID
	if meta := m.db.Content.Meta; meta != nil && meta.RecycleBinEnabled.Bool {
		recycleBin = &meta.RecycleBinUUID
	}

	var walk func(g *gokeepasslib.Group, path []string)
	walk = func(g *gokeepasslib.Group, path []string) {
		if recycleBin != nil && g.UUID.Compare(*recycleBin) {
			return
		}
		path = append(path, g.Name)
		for i := range g.Entries {
			e := &g.Entries[i]
			if ref.matches(e, path) {
				matches = append(matches, e)
			}
		}
		for i := range g.Groups {
			walk(&g.Groups[i], path)
		}
	}
	for i := range m.db.Content.Root.Groups {
		walk(&m.db.Content.Root.Groups[i], nil)
	}

	switch len(matches) {
	case 0:
		return "", fmt.Errorf("%s: entry %w", ref, ErrNotFound)
	case 1:
	default:
		return "", fmt.Errorf("%s: matches %d entries; add group segments or use %suuid:<uuid>/%s",
			ref, len(matches), RefScheme, ref.Field)
	}

	entry := matches[0]
	if strings.EqualFold(ref.Field, "totp") {
		cfg, _, ok := parseEntryTOTP(*entry)
		if !ok {
			return "", fmt.Errorf("%s: field %q %w", ref, ref.Field, ErrNotFound)
		}
		code, err := generateTOTP(cfg, time.Now())
		if err != nil {
			return "", err
		}
		return code.Code, nil
	}
	keys, ok := fieldAliases[strings.ToLower(ref.Field)]
	if !ok {
		keys = []string{ref.Field}
	}
	for _, k := range keys {
		if v := entry.Get(k); v != nil {
			return v.Value.Content, nil
		}
	}
	// Custom string fields: fall back to a case-insensitive match.
	for _, v := range entry.Values {
		if strings.EqualFold(v.Key, ref.Field) {
			return v.Value.Content, nil
		}
	}
	return "", fmt.Errorf("%s: field %q %w", ref, ref.Field, ErrNotFound)
}

func (r Ref) matches(e *gokeepasslib.Entry, groupPath []string) bool {
	if r.UUID != "" {
		return uuidToString(e.UUID) == r.UUID
	}
	if e.GetTitle() != r.Title {
		return false
	}
	if len(r.Groups) == 0 {
		return true
	}
	// Allow the path with or without the top-level (root) group.
	return slices.Equal(groupPath, r.Groups) ||
		(len(groupPath) > 0 && slices.Equal(groupPath[1:], r.Groups))
}
