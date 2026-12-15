// Package cli implements the kpass command-line tool: resolving kpass://
// references from a KeePass database into templates, environment files, and
// child-process environments so secrets never need to sit on disk in plaintext.
package cli

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/benjih/kpass/internal/keepass"
)

// Resolver looks up the value a reference points at.
type Resolver interface {
	Resolve(keepass.Ref) (string, error)
}

// templateRef matches {{ kpass://... }} placeholders.
var templateRef = regexp.MustCompile(`\{\{\s*(kpass://[^{}]*?)\s*\}\}`)

// Render replaces every {{ kpass://... }} placeholder in tpl with its resolved
// value. It fails on the first reference that cannot be parsed or resolved.
func Render(tpl string, r Resolver) (string, error) {
	if err := prefetch(r, templateRefs(tpl)); err != nil {
		return "", err
	}
	var firstErr error
	out := templateRef.ReplaceAllStringFunc(tpl, func(m string) string {
		if firstErr != nil {
			return m
		}
		raw := templateRef.FindStringSubmatch(m)[1]
		v, err := resolveString(raw, r)
		if err != nil {
			firstErr = err
			return m
		}
		return v
	})
	if firstErr != nil {
		return "", firstErr
	}
	return out, nil
}

func resolveString(raw string, r Resolver) (string, error) {
	ref, err := keepass.ParseRef(raw)
	if err != nil {
		return "", err
	}
	return r.Resolve(ref)
}

// resolveValue resolves an environment value: a bare kpass:// reference is
// replaced wholesale; otherwise any {{ kpass://... }} placeholders are rendered.
func resolveValue(v string, r Resolver) (string, error) {
	if strings.HasPrefix(v, keepass.RefScheme) {
		return resolveString(v, r)
	}
	return Render(v, r)
}

// prefetcher is implemented by resolvers that can resolve many references in
// one request (one approval prompt in the app instead of one per reference).
type prefetcher interface {
	Prefetch([]keepass.Ref) error
}

// prefetch parses every reference up front, so a typo fails before anything
// is resolved, and hands them to r in one batch if it supports that.
func prefetch(r Resolver, raws []string) error {
	refs := make([]keepass.Ref, 0, len(raws))
	for _, raw := range raws {
		ref, err := keepass.ParseRef(raw)
		if err != nil {
			return err
		}
		refs = append(refs, ref)
	}
	if p, ok := r.(prefetcher); ok && len(refs) > 0 {
		return p.Prefetch(refs)
	}
	return nil
}

// templateRefs returns the references in tpl's {{ }} placeholders.
func templateRefs(tpl string) []string {
	var raws []string
	for _, m := range templateRef.FindAllStringSubmatch(tpl, -1) {
		raws = append(raws, m[1])
	}
	return raws
}

// valueRefs returns the references in an environment value (see resolveValue).
func valueRefs(v string) []string {
	if strings.HasPrefix(v, keepass.RefScheme) {
		return []string{v}
	}
	return templateRefs(v)
}

// EnvVar is one KEY=VALUE pair from an env file.
type EnvVar struct {
	Key   string
	Value string
}

// ParseEnvFile reads dotenv-style lines: KEY=VALUE, optional "export "
// prefix, # comments, blank lines, and single- or double-quoted values.
func ParseEnvFile(rd io.Reader) ([]EnvVar, error) {
	var vars []EnvVar
	sc := bufio.NewScanner(rd)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", n)
		}
		val = strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
			val = val[1 : len(val)-1]
		} else if i := strings.Index(val, " #"); i >= 0 && !strings.Contains(val, keepass.RefScheme) {
			// Inline comment. Skipped when the value holds a reference, since
			// entry titles like "Server #2" are common; quote to be explicit.
			val = strings.TrimSpace(val[:i])
		}
		vars = append(vars, EnvVar{Key: key, Value: val})
	}
	return vars, sc.Err()
}

// containsRef reports whether v needs resolving.
func containsRef(v string) bool {
	return strings.HasPrefix(v, keepass.RefScheme) || templateRef.MatchString(v)
}
