package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/benjih/kpass/internal/agent"
	"github.com/benjih/kpass/internal/keepass"
	"github.com/tobischo/gokeepasslib/v3"
	"github.com/tobischo/gokeepasslib/v3/wrappers"
)

type mapResolver map[string]string

func (m mapResolver) Resolve(r keepass.Ref) (string, error) {
	if v, ok := m[r.String()]; ok {
		return v, nil
	}
	return "", errors.New("unknown " + r.String())
}

func TestRender(t *testing.T) {
	r := mapResolver{"kpass://Work/DB/password": "s3cret", "kpass://Work/DB/username": "app"}
	tests := []struct{ in, want, wantErr string }{
		{in: "no refs here {{ not.a.ref }}", want: "no refs here {{ not.a.ref }}"},
		{in: "u={{kpass://Work/DB/username}} p={{ kpass://Work/DB/password }}", want: "u=app p=s3cret"},
		{in: "dsn: postgres://{{ kpass://Work/DB/username }}:{{ kpass://Work/DB/password }}@db/app\n", want: "dsn: postgres://app:s3cret@db/app\n"},
		{in: "{{ kpass://Work/DB/missing }}", wantErr: "unknown"},
		{in: "{{ kpass://bad }}", wantErr: "invalid reference"},
	}
	for _, tt := range tests {
		got, err := Render(tt.in, r)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Render(%q) = %q, %v; want error %q", tt.in, got, err, tt.wantErr)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("Render(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestParseEnvFile(t *testing.T) {
	in := `
# comment
PLAIN=value
export EXPORTED=kpass://Work/DB/password
SPACED = kpass://Work/Postgres Prod/password
DQ="quoted # not a comment"
SQ='single'
TRAILING=value # comment
HASH_TITLE=kpass://Servers/Server #2/password
EMPTY=
`
	got, err := ParseEnvFile(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []EnvVar{
		{"PLAIN", "value"},
		{"EXPORTED", "kpass://Work/DB/password"},
		{"SPACED", "kpass://Work/Postgres Prod/password"},
		{"DQ", "quoted # not a comment"},
		{"SQ", "single"},
		{"TRAILING", "value"},
		{"HASH_TITLE", "kpass://Servers/Server #2/password"},
		{"EMPTY", ""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ParseEnvFile =\n%v\nwant\n%v", got, want)
	}

	if _, err := ParseEnvFile(strings.NewReader("NOEQUALS\n")); err == nil {
		t.Error("expected error for line without =")
	}
}

func TestBuildEnv(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.env")
	f2 := filepath.Join(dir, "b.env")
	os.WriteFile(f1, []byte("DB_PASS=kpass://Work/DB/password\nOVERRIDE=first\n"), 0o600)
	os.WriteFile(f2, []byte("OVERRIDE=second\nDSN=postgres://{{ kpass://Work/DB/username }}@db\n"), 0o600)

	r := mapResolver{"kpass://Work/DB/password": "s3cret", "kpass://Work/DB/username": "app", "kpass://Inherited/x": "from-env"}
	got, err := buildEnv([]string{"PATH=/bin", "INHERITED=kpass://Inherited/x", "OVERRIDE=base"}, []string{f1, f2}, r)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"PATH=/bin", "INHERITED=from-env", "OVERRIDE=second", "DB_PASS=s3cret", "DSN=postgres://app@db"}
	if !slices.Equal(got, want) {
		t.Errorf("buildEnv = %v, want %v", got, want)
	}

	if _, err := buildEnv(nil, []string{filepath.Join(dir, "missing.env")}, r); err == nil {
		t.Error("expected error for missing env file")
	}
}

// writeTestDB creates a database with Root/Work/DB and returns its path.
func writeTestDB(t *testing.T, password string) string {
	t.Helper()
	db := gokeepasslib.NewDatabase()
	db.Credentials = gokeepasslib.NewPasswordCredentials(password)
	e := gokeepasslib.NewEntry()
	e.Values = []gokeepasslib.ValueData{
		{Key: "Title", Value: gokeepasslib.V{Content: "DB"}},
		{Key: "UserName", Value: gokeepasslib.V{Content: "app"}},
		{Key: "Password", Value: gokeepasslib.V{Content: "s3cret", Protected: wrappers.NewBoolWrapper(true)}},
	}
	work := gokeepasslib.NewGroup()
	work.Name = "Work"
	work.Entries = []gokeepasslib.Entry{e}
	root := gokeepasslib.NewGroup()
	root.Name = "Root"
	root.Groups = []gokeepasslib.Group{work}
	db.Content.Root.Groups = []gokeepasslib.Group{root}
	if err := db.LockProtectedEntries(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.kdbx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := gokeepasslib.NewEncoder(f).Encode(db); err != nil {
		t.Fatal(err)
	}
	return path
}

type harness struct {
	env      Env
	stdout   *bytes.Buffer
	stderr   *bytes.Buffer
	prompts  int
	execArgv []string
	execEnv  []string
}

func newHarness(dbPath, password, stdin string) *harness {
	h := &harness{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	vars := map[string]string{"KPASS_DB": dbPath}
	h.env = Env{
		Stdin:   strings.NewReader(stdin),
		Stdout:  h.stdout,
		Stderr:  h.stderr,
		Getenv:  func(k string) string { return vars[k] },
		Environ: func() []string { return []string{"PATH=" + os.Getenv("PATH"), "KEEP=1"} },
		Password: func(string) (string, error) {
			h.prompts++
			return password, nil
		},
		Exec: func(argv0 string, argv, env []string) error {
			h.execArgv = argv
			h.execEnv = env
			return nil
		},
	}
	return h
}

func TestCmdRead(t *testing.T) {
	db := writeTestDB(t, "pw")

	h := newHarness(db, "pw", "")
	if code := Main([]string{"read", "kpass://Work/DB/password"}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if h.stdout.String() != "s3cret\n" {
		t.Errorf("stdout = %q", h.stdout)
	}

	h = newHarness(db, "pw", "")
	Main([]string{"read", "-n", "kpass://DB/username"}, h.env)
	if h.stdout.String() != "app" {
		t.Errorf("stdout with -n = %q", h.stdout)
	}

	h = newHarness(db, "wrong", "")
	if code := Main([]string{"read", "kpass://Work/DB/password"}, h.env); code == 0 {
		t.Error("expected failure with wrong password")
	}
	if h.stdout.Len() != 0 {
		t.Errorf("stdout should be empty on failure, got %q", h.stdout)
	}

	h = newHarness("", "pw", "")
	if code := Main([]string{"read", "kpass://Work/DB/password"}, h.env); code == 0 ||
		!strings.Contains(h.stderr.String(), "KPASS_DB") {
		t.Errorf("expected missing-db error, got %d %q", code, h.stderr)
	}
}

func TestCmdInject(t *testing.T) {
	db := writeTestDB(t, "pw")
	tpl := "user={{ kpass://Work/DB/username }}\npass={{ kpass://Work/DB/password }}\n"
	want := "user=app\npass=s3cret\n"

	// stdin → stdout, one prompt for two refs.
	h := newHarness(db, "pw", tpl)
	if code := Main([]string{"inject"}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if h.stdout.String() != want || h.prompts != 1 {
		t.Errorf("stdout = %q, prompts = %d", h.stdout, h.prompts)
	}

	// No refs → no prompt.
	h = newHarness(db, "pw", "plain text\n")
	Main([]string{"inject"}, h.env)
	if h.prompts != 0 || h.stdout.String() != "plain text\n" {
		t.Errorf("plain template: prompts = %d, stdout = %q", h.prompts, h.stdout)
	}

	// File → file with 0600, refuses to overwrite without -f.
	dir := t.TempDir()
	in := filepath.Join(dir, "config.tpl")
	out := filepath.Join(dir, "config")
	os.WriteFile(in, []byte(tpl), 0o644)
	h = newHarness(db, "pw", "")
	if code := Main([]string{"inject", "-i", in, "-o", out}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	assertFile(t, out, want, 0o600)

	h = newHarness(db, "pw", "")
	if code := Main([]string{"inject", "-i", in, "-o", out}, h.env); code == 0 {
		t.Error("expected refusal to overwrite without -f")
	}

	os.WriteFile(out, []byte("old"), 0o644)
	h = newHarness(db, "pw", "")
	if code := Main([]string{"inject", "-f", "-i", in, "-o", out}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	assertFile(t, out, want, 0o600)

	// A failed resolve must not create the output file.
	bad := filepath.Join(dir, "bad")
	h = newHarness(db, "pw", "{{ kpass://Work/DB/nope }}")
	if code := Main([]string{"inject", "-o", bad}, h.env); code == 0 {
		t.Error("expected failure for missing field")
	}
	if _, err := os.Stat(bad); !errors.Is(err, os.ErrNotExist) {
		t.Error("output file created despite failure")
	}
}

func assertFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("%s = %q, want %q", path, got, content)
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != mode {
		t.Errorf("%s mode = %v, want %v", path, fi.Mode().Perm(), mode)
	}
}

func TestCmdRun(t *testing.T) {
	db := writeTestDB(t, "pw")
	envFile := filepath.Join(t.TempDir(), ".env.tpl")
	os.WriteFile(envFile, []byte("DB_PASSWORD=kpass://Work/DB/password\n"), 0o600)

	h := newHarness(db, "pw", "")
	if code := Main([]string{"run", "--env-file", envFile, "--", "sh", "-c", "echo hi"}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if !slices.Equal(h.execArgv, []string{"sh", "-c", "echo hi"}) {
		t.Errorf("argv = %v", h.execArgv)
	}
	if !slices.Contains(h.execEnv, "DB_PASSWORD=s3cret") || !slices.Contains(h.execEnv, "KEEP=1") {
		t.Errorf("env = %v", h.execEnv)
	}

	h = newHarness(db, "pw", "")
	if code := Main([]string{"run", "--"}, h.env); code == 0 {
		t.Error("expected error with no command")
	}
	h = newHarness(db, "pw", "")
	if code := Main([]string{"run", "--", "definitely-not-a-real-command-kpass"}, h.env); code == 0 {
		t.Error("expected error for unknown command")
	}
}

func TestVersionBanner(t *testing.T) {
	h := newHarness("", "", "")
	Main([]string{"--version"}, h.env)
	if !strings.HasPrefix(h.stdout.String(), VersionBanner+" ") {
		t.Errorf("version output = %q", h.stdout)
	}
}

type fakeAgent struct {
	unlocked bool
	db       string
	deny     bool
	values   map[string]string
	requests []agent.Request
}

func (f *fakeAgent) Do(req agent.Request) (agent.Response, error) {
	f.requests = append(f.requests, req)
	switch req.Op {
	case agent.OpStatus:
		return agent.Response{OK: true, Unlocked: f.unlocked, DB: f.db}, nil
	case agent.OpResolve:
		if f.deny {
			return agent.Response{Code: agent.CodeDenied, Error: "request denied in KPass"}, nil
		}
		var vals []string
		for _, r := range req.Refs {
			vals = append(vals, f.values[r])
		}
		return agent.Response{OK: true, Values: vals}, nil
	}
	return agent.Response{Code: agent.CodeBadRequest}, nil
}

func (f *fakeAgent) Close() error { return nil }

func (f *fakeAgent) resolveRequests() []agent.Request {
	var out []agent.Request
	for _, r := range f.requests {
		if r.Op == agent.OpResolve {
			out = append(out, r)
		}
	}
	return out
}

func withAgent(h *harness, f *fakeAgent) {
	h.env.Agent = func() (AgentConn, error) { return f, nil }
}

func TestAgentBatchesAllReferences(t *testing.T) {
	f := &fakeAgent{unlocked: true, db: "/somewhere/else.kdbx", values: map[string]string{
		"kpass://Work/DB/username": "app", "kpass://Work/DB/password": "agent-secret",
	}}
	h := newHarness("", "pw", "u={{ kpass://Work/DB/username }} p={{ kpass://Work/DB/password }} again={{ kpass://Work/DB/password }}")
	withAgent(h, f)
	if code := Main([]string{"inject"}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if h.stdout.String() != "u=app p=agent-secret again=agent-secret" {
		t.Errorf("stdout = %q", h.stdout)
	}
	reqs := f.resolveRequests()
	if len(reqs) != 1 || len(reqs[0].Refs) != 2 || reqs[0].Client != "kpass inject" {
		t.Errorf("resolve requests = %+v (want one batched request, deduplicated)", reqs)
	}
	if h.prompts != 0 {
		t.Error("prompted for the master password despite the agent")
	}
}

func TestAgentRunBatchesEnv(t *testing.T) {
	f := &fakeAgent{unlocked: true, values: map[string]string{"kpass://A/x": "1", "kpass://B/y": "2"}}
	envFile := filepath.Join(t.TempDir(), ".env.tpl")
	os.WriteFile(envFile, []byte("X=kpass://A/x\nY=pre-{{ kpass://B/y }}\n"), 0o600)
	h := newHarness("", "", "")
	withAgent(h, f)
	if code := Main([]string{"run", "--env-file", envFile, "--", "true"}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if !slices.Contains(h.execEnv, "X=1") || !slices.Contains(h.execEnv, "Y=pre-2") {
		t.Errorf("env = %v", h.execEnv)
	}
	if n := len(f.resolveRequests()); n != 1 {
		t.Errorf("%d resolve requests, want 1", n)
	}
}

func TestAgentDenialIsFinal(t *testing.T) {
	db := writeTestDB(t, "pw")
	f := &fakeAgent{unlocked: true, db: db, deny: true}
	h := newHarness(db, "pw", "")
	withAgent(h, f)
	if code := Main([]string{"read", "kpass://Work/DB/password"}, h.env); code == 0 {
		t.Fatal("expected failure after denial")
	}
	if h.prompts != 0 || h.stdout.Len() != 0 {
		t.Errorf("denial fell back to the database: prompts=%d stdout=%q", h.prompts, h.stdout)
	}
	if !strings.Contains(h.stderr.String(), "denied") {
		t.Errorf("stderr = %q", h.stderr)
	}
}

func TestAgentFallbacks(t *testing.T) {
	db := writeTestDB(t, "pw")

	tests := []struct {
		name       string
		dbPath     string
		agent      *fakeAgent // nil: not running
		args       []string
		wantOut    string
		wantErr    string
		wantPrompt bool
	}{
		{name: "locked, db given", dbPath: db, agent: &fakeAgent{unlocked: false}, wantOut: "s3cret\n", wantPrompt: true},
		{name: "locked, no db", agent: &fakeAgent{unlocked: false}, wantErr: "KPass is locked"},
		{name: "not running, db given", dbPath: db, wantOut: "s3cret\n", wantPrompt: true},
		{name: "not running, no db", wantErr: "KPass is not running"},
		{name: "app has another db open", dbPath: db, agent: &fakeAgent{unlocked: true, db: "/other.kdbx"}, wantOut: "s3cret\n", wantPrompt: true},
		{name: "app has same db open", dbPath: db, agent: &fakeAgent{unlocked: true, db: db, values: map[string]string{"kpass://Work/DB/password": "via-agent"}}, wantOut: "via-agent\n"},
		{name: "--no-agent", dbPath: db, agent: &fakeAgent{unlocked: true, db: db}, args: []string{"--no-agent"}, wantOut: "s3cret\n", wantPrompt: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(tt.dbPath, "pw", "")
			if tt.agent != nil {
				withAgent(h, tt.agent)
			} else {
				h.env.Agent = func() (AgentConn, error) { return nil, agent.ErrNotRunning }
			}
			args := append([]string{"read"}, tt.args...)
			code := Main(append(args, "kpass://Work/DB/password"), h.env)
			if tt.wantErr != "" {
				if code == 0 || !strings.Contains(h.stderr.String(), tt.wantErr) {
					t.Errorf("exit %d, stderr %q; want error %q", code, h.stderr, tt.wantErr)
				}
				return
			}
			if code != 0 || h.stdout.String() != tt.wantOut {
				t.Errorf("exit %d, stdout %q, stderr %q; want %q", code, h.stdout, h.stderr, tt.wantOut)
			}
			if (h.prompts > 0) != tt.wantPrompt {
				t.Errorf("prompts = %d, wantPrompt %v", h.prompts, tt.wantPrompt)
			}
			if tt.agent != nil && tt.args != nil && len(tt.agent.requests) > 0 {
				t.Error("--no-agent still contacted the agent")
			}
		})
	}
}
