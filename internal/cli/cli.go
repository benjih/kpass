package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/benjih/kpass/internal/agent"
	"github.com/benjih/kpass/internal/keepass"
	"github.com/benjih/kpass/internal/version"
)

// VersionBanner prefixes `kpass --version` output. The GUI's installer looks
// for it to recognise a CLI binary it installed itself.
const VersionBanner = "kpass-cli"

const usage = `kpass — inject secrets from a KeePass database

Usage:
  kpass read   [db flags] [-n] kpass://[group/]entry/field
  kpass inject [db flags] [-i template] [-o output] [-f]
  kpass run    [db flags] [--env-file FILE]... -- command [args...]
  kpass version

References:
  kpass://Work/Stripe/password     entry "Stripe" in group "Work"
  kpass://Stripe/API Key           custom field, entry found anywhere
  kpass://uuid:<32 hex>/password   entry by UUID
  Fields: title, username, password, url, notes, totp, or any custom field name.
  Templates use {{ kpass://... }} placeholders.

Secrets come from the KPass app when it is running with the database
unlocked; you approve each request there. Otherwise kpass opens the
database itself and asks for the master password on the terminal.

Database flags (all commands):
  --db PATH        .kdbx file (default $KPASS_DB); with the app running,
                   it is only used if the app has a different file open
  --keyfile PATH   key file   (default $KPASS_KEYFILE)
  --no-agent       never use the KPass app ($KPASS_NO_AGENT=1)
`

// Env is the process environment the CLI runs with; swapped out in tests.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Environ        func() []string
	// Password prompts for the master password of the given database.
	Password func(dbPath string) (string, error)
	// Exec replaces the current process; see syscall.Exec.
	Exec func(argv0 string, argv []string, env []string) error
	// Agent connects to the running KPass app; nil disables it.
	Agent func() (AgentConn, error)
	// Open hands a URL to the desktop (xdg-open), used to launch KPass.
	Open func(url string) error
}

// AgentConn is a connection to the running KPass app.
type AgentConn interface {
	Do(agent.Request) (agent.Response, error)
	Close() error
}

func dialAgent() (AgentConn, error) { return agent.Dial() }

func xdgOpen(u string) error {
	cmd := exec.Command("xdg-open", u)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil // keep the native messaging pipe clean
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// DefaultEnv wires the CLI to the real process.
func DefaultEnv() Env {
	return Env{
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
		Getenv:   os.Getenv,
		Environ:  os.Environ,
		Password: promptPassword,
		Exec:     syscall.Exec,
		Agent:    dialAgent,
		Open:     xdgOpen,
	}
}

// Main runs the CLI and returns the process exit code.
func Main(args []string, env Env) int {
	if err := run(args, env); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(env.Stderr, "kpass:", err)
		return 1
	}
	return 0
}

func run(args []string, env Env) error {
	if isNativeHostInvocation(args) {
		return cmdNativeHost(env)
	}
	if len(args) == 0 {
		fmt.Fprint(env.Stderr, usage)
		return errors.New("no command given")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "read":
		return cmdRead(rest, env)
	case "inject":
		return cmdInject(rest, env)
	case "run":
		return cmdRun(rest, env)
	case "native-host":
		return cmdNativeHost(env)
	case "version", "--version", "-v":
		fmt.Fprintln(env.Stdout, VersionBanner, version.String())
		return nil
	case "help", "--help", "-h":
		fmt.Fprint(env.Stdout, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q (see kpass help)", cmd)
	}
}

// dbFlags registers --db/--keyfile/--no-agent and returns a lazy resolver.
func dbFlags(fs *flag.FlagSet, env Env) *lazyResolver {
	lr := &lazyResolver{env: env, client: fs.Name()}
	fs.StringVar(&lr.dbPath, "db", env.Getenv("KPASS_DB"), "path to the .kdbx database")
	fs.StringVar(&lr.keyFile, "keyfile", env.Getenv("KPASS_KEYFILE"), "path to a KeePass key file")
	fs.BoolVar(&lr.noAgent, "no-agent", env.Getenv("KPASS_NO_AGENT") != "", "don't use the running KPass app")
	return lr
}

func newFlagSet(name string, env Env) *flag.FlagSet {
	fs := flag.NewFlagSet("kpass "+name, flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	return fs
}

// lazyResolver resolves references through the running KPass app when it
// has the database unlocked, otherwise by opening the database directly
// (prompting for the password). Nothing happens until the first reference
// needs resolving, so templates without references never prompt.
type lazyResolver struct {
	env     Env
	client  string // shown in the app's approval prompt
	dbPath  string
	keyFile string
	noAgent bool

	m     *keepass.Manager
	cache map[string]string
}

// Prefetch resolves refs in one go, so the app shows a single approval
// prompt for a whole template or env file.
func (l *lazyResolver) Prefetch(refs []keepass.Ref) error {
	var todo []keepass.Ref
	seen := map[string]bool{}
	for _, r := range refs {
		k := r.String()
		if _, ok := l.cache[k]; ok || seen[k] {
			continue
		}
		seen[k] = true
		todo = append(todo, r)
	}
	if len(todo) == 0 {
		return nil
	}
	if l.cache == nil {
		l.cache = map[string]string{}
	}

	if l.m == nil {
		values, err := l.viaAgent(todo)
		if err == nil {
			for i, r := range todo {
				l.cache[r.String()] = values[i]
			}
			return nil
		}
		if !errors.Is(err, errAgentUnavailable) {
			return err
		}
		if err := l.open(); err != nil {
			return err
		}
	}
	for _, r := range todo {
		v, err := l.m.Resolve(r)
		if err != nil {
			return err
		}
		l.cache[r.String()] = v
	}
	return nil
}

func (l *lazyResolver) Resolve(ref keepass.Ref) (string, error) {
	if err := l.Prefetch([]keepass.Ref{ref}); err != nil {
		return "", err
	}
	return l.cache[ref.String()], nil
}

// errAgentUnavailable means "fall back to opening the database directly".
var errAgentUnavailable = errors.New("agent unavailable")

func (l *lazyResolver) viaAgent(refs []keepass.Ref) ([]string, error) {
	if l.noAgent || l.env.Agent == nil {
		return nil, errAgentUnavailable
	}
	c, err := l.env.Agent()
	if err != nil {
		return nil, l.unavailable("KPass is not running")
	}
	defer c.Close()

	st, err := c.Do(agent.Request{Op: agent.OpStatus})
	if err != nil || !st.OK {
		return nil, l.unavailable("KPass is not responding")
	}
	if !st.Unlocked {
		return nil, l.unavailable("KPass is locked")
	}
	if l.dbPath != "" && !sameFile(l.dbPath, st.DB) {
		// The app has a different database open than the one asked for.
		return nil, errAgentUnavailable
	}

	raw := make([]string, len(refs))
	for i, r := range refs {
		raw[i] = r.String()
	}
	resp, err := c.Do(agent.Request{Op: agent.OpResolve, Client: l.client, Refs: raw})
	if err != nil {
		return nil, err
	}
	if err := resp.Err(); err != nil {
		if agent.IsCode(err, agent.CodeLocked) {
			return nil, l.unavailable("KPass is locked")
		}
		return nil, err
	}
	if len(resp.Values) != len(refs) {
		return nil, errors.New("agent returned the wrong number of values")
	}
	return resp.Values, nil
}

// unavailable falls back to the database when one was given, and otherwise
// explains how to proceed.
func (l *lazyResolver) unavailable(why string) error {
	if l.dbPath != "" {
		return errAgentUnavailable
	}
	return fmt.Errorf("%s: unlock your database in KPass, or pass --db / set KPASS_DB", why)
}

func (l *lazyResolver) open() error {
	if l.dbPath == "" {
		return errors.New("no database given: pass --db or set KPASS_DB")
	}
	password, err := l.env.Password(l.dbPath)
	if err != nil {
		return err
	}
	m := keepass.NewManager()
	if !m.OpenWithKeyFile(l.dbPath, password, l.keyFile) {
		return fmt.Errorf("opening %s: %s", l.dbPath, m.LastError())
	}
	l.m = m
	return nil
}

func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ai, err1 := os.Stat(a)
	bi, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ai, bi)
}

func cmdRead(args []string, env Env) error {
	fs := newFlagSet("read", env)
	r := dbFlags(fs, env)
	noNewline := fs.Bool("n", false, "do not print a trailing newline")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("read takes exactly one kpass:// reference")
	}
	v, err := resolveString(fs.Arg(0), r)
	if err != nil {
		return err
	}
	if !*noNewline {
		v += "\n"
	}
	_, err = io.WriteString(env.Stdout, v)
	return err
}

func cmdInject(args []string, env Env) error {
	fs := newFlagSet("inject", env)
	r := dbFlags(fs, env)
	in := fs.String("i", "", "template file (default stdin)")
	out := fs.String("o", "", "output file, created with mode 0600 (default stdout)")
	force := fs.Bool("f", false, "overwrite the output file if it exists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	var tpl []byte
	var err error
	if *in == "" {
		tpl, err = io.ReadAll(env.Stdin)
	} else {
		tpl, err = os.ReadFile(*in)
	}
	if err != nil {
		return err
	}
	rendered, err := Render(string(tpl), r)
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = io.WriteString(env.Stdout, rendered)
		return err
	}
	return writePrivate(*out, []byte(rendered), *force)
}

// writePrivate writes data to path with mode 0600. Without force it refuses
// to replace an existing file; with force it replaces it atomically.
func writePrivate(path string, data []byte, force bool) error {
	if !force {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s already exists (use -f to overwrite)", path)
		}
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			os.Remove(path)
			return err
		}
		return f.Close()
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".kpass-inject-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func cmdRun(args []string, env Env) error {
	fs := newFlagSet("run", env)
	r := dbFlags(fs, env)
	var envFiles stringList
	fs.Var(&envFiles, "env-file", "dotenv file whose values may be kpass:// references (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	argv := fs.Args()
	if len(argv) == 0 {
		return errors.New("run needs a command after --")
	}

	childEnv, err := buildEnv(env.Environ(), envFiles, r)
	if err != nil {
		return err
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	return env.Exec(path, argv, childEnv)
}

// buildEnv layers env files over the inherited environment (later files win)
// and resolves every value that contains a reference, inherited ones included.
func buildEnv(base []string, envFiles []string, r Resolver) ([]string, error) {
	var keys []string
	vals := map[string]string{}
	set := func(k, v string) {
		if _, ok := vals[k]; !ok {
			keys = append(keys, k)
		}
		vals[k] = v
	}
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		set(k, v)
	}
	for _, path := range envFiles {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		vars, err := ParseEnvFile(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, v := range vars {
			set(v.Key, v.Value)
		}
	}

	var raws []string
	for _, k := range keys {
		raws = append(raws, valueRefs(vals[k])...)
	}
	if err := prefetch(r, raws); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(keys))
	for _, k := range keys {
		v := vals[k]
		if containsRef(v) {
			resolved, err := resolveValue(v, r)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			v = resolved
		}
		out = append(out, k+"="+v)
	}
	return out, nil
}
