package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/benjih/kpass/internal/keepass"
)

// Vault is the database the server reads from. Implementations must be safe
// for concurrent use.
type Vault interface {
	// Status reports whether a database is unlocked and its path.
	Status() (unlocked bool, dbPath string)
	Resolve(refs []keepass.Ref) ([]string, error)
	Logins(page string) ([]keepass.Login, error)
	Credential(page string, uuid string) (keepass.Login, error)
}

// Prompt is an approval question shown to the user.
type Prompt struct {
	Title string
	Lines []string
	// RememberLabel describes what "don't ask again" covers.
	RememberLabel string
}

// UI is the app side of the server: approval prompts and raising the window.
type UI interface {
	// Approve blocks until the user answers or ctx ends (treated as deny).
	// remember asks to skip future prompts with the same scope until Forget.
	Approve(ctx context.Context, p Prompt) (allow, remember bool)
	// Show raises the window, filtered to host if non-empty.
	Show(host string)
}

// ErrAlreadyRunning means another KPass instance owns the socket.
var ErrAlreadyRunning = errors.New("another KPass instance is already serving the agent socket")

// Server answers agent requests.
type Server struct {
	Vault Vault
	UI    UI
	// ApprovalTimeout bounds how long a request waits for the user.
	ApprovalTimeout time.Duration

	ln   net.Listener
	path string

	approveMu  sync.Mutex // one prompt at a time
	mu         sync.Mutex
	remembered map[string]bool
}

// Listen creates the socket at path (mode 0600, directory 0700).
func (s *Server) Listen(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
			c.Close()
			return ErrAlreadyRunning
		}
		os.Remove(path) // stale socket from a crashed instance
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return err
	}
	s.ln, s.path = ln, path
	return nil
}

// Serve accepts connections until Close.
func (s *Server) Serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.serveConn(conn)
	}
}

// Close stops listening and removes the socket.
func (s *Server) Close() {
	if s.ln != nil {
		s.ln.Close()
		os.Remove(s.path)
	}
}

// Forget drops every "don't ask again" decision; call when the database is
// closed or locked.
func (s *Server) Forget() {
	s.mu.Lock()
	s.remembered = nil
	s.mu.Unlock()
}

const maxRequestBytes = 64 << 10

func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()
	if !sameUser(conn) {
		return
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 4096), maxRequestBytes)
	enc := json.NewEncoder(conn)
	for {
		conn.SetReadDeadline(time.Now().Add(5 * time.Minute))
		if !sc.Scan() {
			return
		}
		var req Request
		var resp Response
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			resp = fail(CodeBadRequest, "malformed request")
		} else {
			resp = s.Handle(req)
		}
		if err := enc.Encode(resp); err != nil {
			return
		}
	}
}

// sameUser reports whether the peer runs as this process's user.
func sameUser(conn net.Conn) bool {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return false
	}
	var cred *syscall.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil || credErr != nil {
		return false
	}
	return int(cred.Uid) == os.Getuid()
}

func fail(code, msg string) Response {
	return Response{Code: code, Error: msg}
}

func failErr(err error) Response {
	switch {
	case errors.Is(err, keepass.ErrNotFound):
		return fail(CodeNotFound, err.Error())
	case errors.Is(err, keepass.ErrNoMatch):
		return fail(CodeNoMatch, err.Error())
	default:
		return fail(CodeError, err.Error())
	}
}

var errLocked = fail(CodeLocked, "KPass is locked; open your database in KPass")

// Handle answers one request. Exported for tests.
func (s *Server) Handle(req Request) Response {
	switch req.Op {
	case OpStatus:
		unlocked, db := s.Vault.Status()
		return Response{OK: true, Unlocked: unlocked, DB: db}
	case OpResolve:
		return s.resolve(req)
	case OpLogins:
		return s.logins(req)
	case OpFill:
		return s.fill(req)
	case OpShow:
		host := ""
		if req.URL != "" {
			if u, err := keepass.PageOrigin(req.URL); err == nil {
				host = u.Hostname()
			}
		}
		s.UI.Show(host)
		return Response{OK: true}
	default:
		return fail(CodeBadRequest, fmt.Sprintf("unknown op %q", req.Op))
	}
}

func (s *Server) resolve(req Request) Response {
	if len(req.Refs) == 0 {
		return fail(CodeBadRequest, "no references given")
	}
	refs := make([]keepass.Ref, len(req.Refs))
	for i, raw := range req.Refs {
		ref, err := keepass.ParseRef(raw)
		if err != nil {
			return fail(CodeBadRequest, err.Error())
		}
		refs[i] = ref
	}
	if unlocked, _ := s.Vault.Status(); !unlocked {
		return errLocked
	}

	client := req.Client
	if client == "" {
		client = "kpass"
	}
	lines := make([]string, len(refs))
	for i, r := range refs {
		lines[i] = r.String()
	}
	title := fmt.Sprintf("%s wants %d secret(s)", client, len(refs))
	if len(refs) == 1 {
		title = fmt.Sprintf("%s wants a secret", client)
	}
	if !s.approve("resolve", Prompt{
		Title:         title,
		Lines:         lines,
		RememberLabel: "Don't ask again for the command-line tool until the database is closed",
	}) {
		return fail(CodeDenied, "request denied in KPass")
	}

	values, err := s.Vault.Resolve(refs)
	if err != nil {
		return failErr(err)
	}
	return Response{OK: true, Values: values}
}

func (s *Server) logins(req Request) Response {
	if _, err := keepass.PageOrigin(req.URL); err != nil {
		return fail(CodeBadRequest, err.Error())
	}
	if unlocked, _ := s.Vault.Status(); !unlocked {
		return errLocked
	}
	logins, err := s.Vault.Logins(req.URL)
	if err != nil {
		return failErr(err)
	}
	return Response{OK: true, Logins: logins}
}

func (s *Server) fill(req Request) Response {
	page, err := keepass.PageOrigin(req.URL)
	if err != nil {
		return fail(CodeBadRequest, err.Error())
	}
	if req.UUID == "" {
		return fail(CodeBadRequest, "no entry given")
	}
	if unlocked, _ := s.Vault.Status(); !unlocked {
		return errLocked
	}

	// Find the entry among this page's matches first, so a request for an
	// entry belonging to another site fails before anything is shown.
	logins, err := s.Vault.Logins(req.URL)
	if err != nil {
		return failErr(err)
	}
	var match *keepass.Login
	for i := range logins {
		if logins[i].UUID == req.UUID {
			match = &logins[i]
		}
	}
	if match == nil {
		return fail(CodeNoMatch, keepass.ErrNoMatch.Error())
	}

	host := page.Hostname()
	who := match.Title
	if match.Username != "" {
		who = fmt.Sprintf("%s (%s)", match.Title, match.Username)
	}
	if !s.approve("fill:"+host, Prompt{
		Title:         fmt.Sprintf("Fill your login on %s?", host),
		Lines:         []string{who},
		RememberLabel: fmt.Sprintf("Don't ask again for %s until the database is closed", host),
	}) {
		return fail(CodeDenied, "request denied in KPass")
	}

	login, err := s.Vault.Credential(req.URL, req.UUID)
	if err != nil {
		return failErr(err)
	}
	return Response{OK: true, Logins: []keepass.Login{login}}
}

// approve asks the user unless they chose "don't ask again" for scope.
func (s *Server) approve(scope string, p Prompt) bool {
	s.approveMu.Lock()
	defer s.approveMu.Unlock()

	s.mu.Lock()
	ok := s.remembered[scope]
	s.mu.Unlock()
	if ok {
		return true
	}

	timeout := s.ApprovalTimeout
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	allow, remember := s.UI.Approve(ctx, p)
	if allow && remember {
		s.mu.Lock()
		if s.remembered == nil {
			s.remembered = map[string]bool{}
		}
		s.remembered[scope] = true
		s.mu.Unlock()
	}
	return allow
}
