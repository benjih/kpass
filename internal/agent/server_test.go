package agent

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/benjih/kpass/internal/keepass"
)

type fakeVault struct {
	unlocked bool
	values   map[string]string
	logins   map[string][]keepass.Login // keyed by host
	pass     map[string]string          // uuid → password
}

func (v *fakeVault) Status() (bool, string) { return v.unlocked, "/db.kdbx" }

func (v *fakeVault) Resolve(refs []keepass.Ref) ([]string, error) {
	out := make([]string, len(refs))
	for i, r := range refs {
		val, ok := v.values[r.String()]
		if !ok {
			return nil, keepass.ErrNotFound
		}
		out[i] = val
	}
	return out, nil
}

func (v *fakeVault) Logins(page string) ([]keepass.Login, error) {
	u, _ := keepass.PageOrigin(page)
	return v.logins[u.Hostname()], nil
}

func (v *fakeVault) Credential(page, uuid string) (keepass.Login, error) {
	logins, _ := v.Logins(page)
	for _, l := range logins {
		if l.UUID == uuid {
			l.Password = v.pass[uuid]
			return l, nil
		}
	}
	return keepass.Login{}, keepass.ErrNoMatch
}

type fakeUI struct {
	mu       sync.Mutex
	allow    bool
	remember bool
	block    bool // never answer; wait for ctx
	prompts  []Prompt
	shown    []string
}

func (u *fakeUI) Approve(ctx context.Context, p Prompt) (bool, bool) {
	u.mu.Lock()
	u.prompts = append(u.prompts, p)
	block, allow, remember := u.block, u.allow, u.remember
	u.mu.Unlock()
	if block {
		<-ctx.Done()
		return false, false
	}
	return allow, remember
}

func (u *fakeUI) Show(host string) {
	u.mu.Lock()
	u.shown = append(u.shown, host)
	u.mu.Unlock()
}

func newTestServer() (*Server, *fakeVault, *fakeUI) {
	v := &fakeVault{
		unlocked: true,
		values:   map[string]string{"kpass://Work/DB/password": "s3cret", "kpass://Work/DB/username": "app"},
		logins: map[string][]keepass.Login{
			"github.com": {{UUID: "gh", Title: "GitHub", Username: "octo"}},
			"bank.com":   {{UUID: "bank", Title: "Bank", Username: "me"}},
		},
		pass: map[string]string{"gh": "gh-pass", "bank": "bank-pass"},
	}
	ui := &fakeUI{allow: true}
	return &Server{Vault: v, UI: ui, ApprovalTimeout: 100 * time.Millisecond}, v, ui
}

func TestResolveApproved(t *testing.T) {
	s, _, ui := newTestServer()
	resp := s.Handle(Request{Op: OpResolve, Client: "kpass run", Refs: []string{"kpass://Work/DB/username", "kpass://Work/DB/password"}})
	if !resp.OK || !slices.Equal(resp.Values, []string{"app", "s3cret"}) {
		t.Fatalf("resp = %+v", resp)
	}
	if len(ui.prompts) != 1 || !strings.Contains(ui.prompts[0].Title, "kpass run") || len(ui.prompts[0].Lines) != 2 {
		t.Errorf("prompts = %+v", ui.prompts)
	}
}

func TestResolveDeniedLockedAndBad(t *testing.T) {
	s, v, ui := newTestServer()
	ui.allow = false
	if resp := s.Handle(Request{Op: OpResolve, Refs: []string{"kpass://Work/DB/password"}}); resp.OK || resp.Code != CodeDenied || resp.Values != nil {
		t.Errorf("denied resp = %+v", resp)
	}

	v.unlocked = false
	n := len(ui.prompts)
	if resp := s.Handle(Request{Op: OpResolve, Refs: []string{"kpass://Work/DB/password"}}); resp.Code != CodeLocked {
		t.Errorf("locked resp = %+v", resp)
	}
	if len(ui.prompts) != n {
		t.Error("prompted while locked")
	}

	if resp := s.Handle(Request{Op: OpResolve, Refs: []string{"op://nope"}}); resp.Code != CodeBadRequest {
		t.Errorf("bad ref resp = %+v", resp)
	}
	if resp := s.Handle(Request{Op: "bogus"}); resp.Code != CodeBadRequest {
		t.Errorf("bogus op resp = %+v", resp)
	}
}

func TestResolveNotFoundAfterApproval(t *testing.T) {
	s, _, _ := newTestServer()
	if resp := s.Handle(Request{Op: OpResolve, Refs: []string{"kpass://Work/DB/missing"}}); resp.Code != CodeNotFound {
		t.Errorf("resp = %+v", resp)
	}
}

func TestApprovalTimeoutDenies(t *testing.T) {
	s, _, ui := newTestServer()
	ui.block = true
	start := time.Now()
	resp := s.Handle(Request{Op: OpResolve, Refs: []string{"kpass://Work/DB/password"}})
	if resp.Code != CodeDenied {
		t.Errorf("resp = %+v", resp)
	}
	if time.Since(start) > 2*time.Second {
		t.Error("timeout not applied")
	}
}

func TestRememberAndForget(t *testing.T) {
	s, _, ui := newTestServer()
	ui.remember = true
	req := Request{Op: OpResolve, Refs: []string{"kpass://Work/DB/password"}}
	s.Handle(req)
	s.Handle(req)
	if len(ui.prompts) != 1 {
		t.Errorf("remembered approval still prompted: %d prompts", len(ui.prompts))
	}
	// Remembering CLI access must not cover browser fills.
	s.Handle(Request{Op: OpFill, URL: "https://github.com/", UUID: "gh"})
	if len(ui.prompts) != 2 {
		t.Errorf("fill used CLI approval: %d prompts", len(ui.prompts))
	}
	s.Forget()
	s.Handle(req)
	if len(ui.prompts) != 3 {
		t.Errorf("Forget did not clear approvals: %d prompts", len(ui.prompts))
	}
}

func TestDeniedIsNotRemembered(t *testing.T) {
	s, _, ui := newTestServer()
	ui.allow, ui.remember = false, true
	req := Request{Op: OpResolve, Refs: []string{"kpass://Work/DB/password"}}
	s.Handle(req)
	ui.allow = true
	if resp := s.Handle(req); !resp.OK || len(ui.prompts) != 2 {
		t.Errorf("resp = %+v, prompts = %d", resp, len(ui.prompts))
	}
}

func TestLoginsAndFill(t *testing.T) {
	s, _, ui := newTestServer()

	resp := s.Handle(Request{Op: OpLogins, URL: "https://github.com/login"})
	if !resp.OK || len(resp.Logins) != 1 || resp.Logins[0].Password != "" {
		t.Fatalf("logins resp = %+v", resp)
	}
	if len(ui.prompts) != 0 {
		t.Error("listing logins prompted")
	}

	resp = s.Handle(Request{Op: OpFill, URL: "https://github.com/login", UUID: "gh"})
	if !resp.OK || resp.Logins[0].Password != "gh-pass" {
		t.Fatalf("fill resp = %+v", resp)
	}
	if !strings.Contains(ui.prompts[0].Title, "github.com") || !strings.Contains(ui.prompts[0].Lines[0], "octo") {
		t.Errorf("prompt = %+v", ui.prompts[0])
	}

	// A page can't fetch another site's entry, and isn't even prompted.
	n := len(ui.prompts)
	resp = s.Handle(Request{Op: OpFill, URL: "https://github.com/", UUID: "bank"})
	if resp.OK || resp.Code != CodeNoMatch || len(ui.prompts) != n {
		t.Errorf("cross-site fill resp = %+v, prompts %d→%d", resp, n, len(ui.prompts))
	}

	for _, bad := range []Request{
		{Op: OpFill, URL: "file:///etc/passwd", UUID: "gh"},
		{Op: OpFill, URL: "https://github.com/"},
		{Op: OpLogins, URL: "chrome://settings"},
	} {
		if resp := s.Handle(bad); resp.Code != CodeBadRequest {
			t.Errorf("Handle(%+v) = %+v", bad, resp)
		}
	}
}

func TestShow(t *testing.T) {
	s, _, ui := newTestServer()
	s.Handle(Request{Op: OpShow, URL: "https://github.com/login"})
	s.Handle(Request{Op: OpShow})
	if !slices.Equal(ui.shown, []string{"github.com", ""}) {
		t.Errorf("shown = %v", ui.shown)
	}
}

func TestSocketRoundTrip(t *testing.T) {
	s, _, _ := newTestServer()
	path := filepath.Join(t.TempDir(), "run", "agent.sock")
	if err := s.Listen(path); err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	defer s.Close()

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("socket mode = %v", fi.Mode().Perm())
	}
	di, _ := os.Stat(filepath.Dir(path))
	if di.Mode().Perm() != 0o700 {
		t.Errorf("socket dir mode = %v", di.Mode().Perm())
	}

	c, err := DialPath(path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	st, err := c.Do(Request{Op: OpStatus})
	if err != nil || !st.OK || !st.Unlocked || st.DB != "/db.kdbx" {
		t.Fatalf("status = %+v, %v", st, err)
	}
	// Several requests on one connection.
	resp, err := c.Do(Request{Op: OpResolve, Refs: []string{"kpass://Work/DB/password"}})
	if err != nil || !slices.Equal(resp.Values, []string{"s3cret"}) {
		t.Fatalf("resolve = %+v, %v", resp, err)
	}
	resp, _ = c.Do(Request{Op: "bogus"})
	var ae *Error
	if err := resp.Err(); !errors.As(err, &ae) || ae.Code != CodeBadRequest {
		t.Errorf("Err() = %v", err)
	}

	// Malformed JSON gets an error response, not a dropped connection.
	raw, _ := net.Dial("unix", path)
	defer raw.Close()
	raw.Write([]byte("{not json\n"))
	buf := make([]byte, 256)
	n, _ := raw.Read(buf)
	if !strings.Contains(string(buf[:n]), CodeBadRequest) {
		t.Errorf("malformed reply = %q", buf[:n])
	}
}

func TestListenRefusesLiveSocketAndReplacesStale(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.sock")
	s1, _, _ := newTestServer()
	if err := s1.Listen(path); err != nil {
		t.Fatal(err)
	}
	go s1.Serve()

	s2, _, _ := newTestServer()
	if err := s2.Listen(path); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Listen = %v, want ErrAlreadyRunning", err)
	}
	s1.Close()

	// Simulate a crash leaving a stale socket file behind.
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatal("stale socket not left behind")
	}
	s3, _, _ := newTestServer()
	if err := s3.Listen(path); err != nil {
		t.Fatalf("Listen over stale socket: %v", err)
	}
	s3.Close()
}
