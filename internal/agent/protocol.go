// Package agent lets the command-line tool and the browser extension get
// secrets from the running, unlocked KPass app instead of re-opening the
// database themselves.
//
// The app listens on a Unix socket in the user's runtime directory. For the
// Flatpak that is $XDG_RUNTIME_DIR/app/com.benjih.KPass, which the sandbox
// shares with the host. Each connection carries newline-delimited JSON: one
// Request per line, answered by one Response.
//
// Only connections from the same user are accepted, and every request that
// returns a secret is approved by the user in the app.
package agent

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/benjih/kpass/internal/keepass"
)

// Ops understood by the server.
const (
	OpStatus  = "status"  // is a database unlocked, and which one
	OpResolve = "resolve" // resolve kpass:// references (needs approval)
	OpLogins  = "logins"  // list logins matching a page URL (no passwords)
	OpFill    = "fill"    // get one login's password for a page URL (needs approval)
	OpShow    = "show"    // raise the window, filtered to a host
)

// Error codes in Response.Code.
const (
	CodeLocked     = "locked"
	CodeDenied     = "denied"
	CodeNotFound   = "not_found"
	CodeNoMatch    = "no_match"
	CodeBadRequest = "bad_request"
	CodeError      = "error"
)

// Request is one client request.
type Request struct {
	Op string `json:"op"`
	// Client names the requester for the approval prompt, e.g. "kpass run".
	Client string   `json:"client,omitempty"`
	Refs   []string `json:"refs,omitempty"`
	URL    string   `json:"url,omitempty"`
	UUID   string   `json:"uuid,omitempty"`
}

// Response answers one Request.
type Response struct {
	OK       bool            `json:"ok"`
	Code     string          `json:"code,omitempty"`
	Error    string          `json:"error,omitempty"`
	Unlocked bool            `json:"unlocked,omitempty"`
	DB       string          `json:"db,omitempty"`
	Values   []string        `json:"values,omitempty"`
	Logins   []keepass.Login `json:"logins,omitempty"`
}

// FlatpakID is the app ID whose runtime directory the Flatpak build uses.
const FlatpakID = "com.benjih.KPass"

const socketName = "agent.sock"

func runtimeDir() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return d
	}
	return filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
}

// ServerSocketPath is where this process should listen.
func ServerSocketPath() string {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		return filepath.Join(runtimeDir(), "app", id, socketName)
	}
	return filepath.Join(runtimeDir(), "kpass", socketName)
}

// ClientSocketPaths lists where a client should look, Flatpak first.
func ClientSocketPaths() []string {
	if p := os.Getenv("KPASS_AGENT_SOCKET"); p != "" {
		return []string{p}
	}
	rt := runtimeDir()
	return []string{
		filepath.Join(rt, "app", FlatpakID, socketName),
		filepath.Join(rt, "kpass", socketName),
	}
}
