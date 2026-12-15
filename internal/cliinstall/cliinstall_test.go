package cliinstall

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// cliBinary is a real build of cmd/kpass-cli, so isOurs is exercised against
// genuine build info.
var cliBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cliinstall-test")
	if err != nil {
		panic(err)
	}
	cliBinary = filepath.Join(dir, "kpass-cli")
	cmd := exec.Command("go", "build", "-o", cliBinary, CLIPackage)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		panic("building kpass-cli: " + err.Error() + "\n" + string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func newInstaller(t *testing.T) *Installer {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "app", "bin", "kpass-cli")
	data, err := os.ReadFile(cliBinary)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(src), 0o755)
	if err := os.WriteFile(src, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return &Installer{
		Source:         src,
		Dest:           filepath.Join(dir, "home", ".local", "bin", "kpass"),
		DisabledMarker: filepath.Join(dir, "config", "kpass", "cli-install-disabled"),
	}
}

func TestSyncFreshInstall(t *testing.T) {
	i := newInstaller(t)
	st := i.Sync()
	if !st.Installed || !st.Enabled || !st.Supported {
		t.Fatalf("status = %+v", st)
	}
	fi, err := os.Stat(i.Dest)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o755 {
		t.Errorf("mode = %v", fi.Mode().Perm())
	}
	out, err := exec.Command(i.Dest, "version").Output()
	if err != nil || !strings.HasPrefix(string(out), "kpass-cli ") {
		t.Errorf("installed binary version = %q, %v", out, err)
	}
	assertNoTempFiles(t, filepath.Dir(i.Dest))
}

func TestSyncIsNoOpWhenCurrent(t *testing.T) {
	i := newInstaller(t)
	i.Sync()
	before, _ := os.Stat(i.Dest)
	i.Sync()
	after, _ := os.Stat(i.Dest)
	if !os.SameFile(before, after) {
		t.Error("current binary was rewritten")
	}
}

func TestSyncUpdatesOurOutdatedCopy(t *testing.T) {
	i := newInstaller(t)
	i.Sync()
	// Simulate an older CLI: still a kpass-cli build, but different bytes.
	old, _ := os.ReadFile(cliBinary)
	old = append(old, 0)
	os.WriteFile(i.Dest, old, 0o755)

	if st := i.Sync(); !st.Installed {
		t.Fatalf("status = %+v", st)
	}
	got, _ := os.ReadFile(i.Dest)
	want, _ := os.ReadFile(i.Source)
	if !bytes.Equal(got, want) {
		t.Error("outdated copy was not replaced")
	}
}

func TestSyncLeavesForeignFilesAlone(t *testing.T) {
	foreignTestBinary, err := os.Executable() // a Go binary, but not kpass-cli
	if err != nil {
		t.Fatal(err)
	}
	foreignBin, _ := os.ReadFile(foreignTestBinary)

	for name, content := range map[string][]byte{
		"script":    []byte("#!/bin/sh\nexec flatpak run --command=kpass-cli com.benjih.KPass \"$@\"\n"),
		"go binary": foreignBin,
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstaller(t)
			os.MkdirAll(filepath.Dir(i.Dest), 0o755)
			os.WriteFile(i.Dest, content, 0o755)

			st := i.Sync()
			if st.Installed || !strings.Contains(st.Message, "not installed by KPass") {
				t.Errorf("status = %+v", st)
			}
			got, _ := os.ReadFile(i.Dest)
			if !bytes.Equal(got, content) {
				t.Error("foreign file was modified")
			}

			// Opting out must not delete it either.
			i.SetEnabled(false)
			if _, err := os.Stat(i.Dest); err != nil {
				t.Error("foreign file was removed on opt-out")
			}
		})
	}
}

func TestSyncLeavesSymlinkAlone(t *testing.T) {
	i := newInstaller(t)
	os.MkdirAll(filepath.Dir(i.Dest), 0o755)
	// Even a symlink to a genuine kpass-cli is the user's own setup.
	if err := os.Symlink(cliBinary, i.Dest); err != nil {
		t.Fatal(err)
	}
	if st := i.Sync(); st.Installed {
		t.Errorf("status = %+v", st)
	}
	if target, err := os.Readlink(i.Dest); err != nil || target != cliBinary {
		t.Error("symlink was replaced")
	}
}

func TestOptOutAndBackIn(t *testing.T) {
	i := newInstaller(t)
	i.Sync()

	st := i.SetEnabled(false)
	if st.Enabled || st.Installed {
		t.Fatalf("after opt-out: %+v", st)
	}
	if _, err := os.Stat(i.Dest); !os.IsNotExist(err) {
		t.Error("binary not removed on opt-out")
	}

	// Startup sync respects the opt-out.
	if st := i.Sync(); st.Installed {
		t.Error("Sync installed despite opt-out")
	}
	if _, err := os.Stat(i.Dest); !os.IsNotExist(err) {
		t.Error("binary reinstalled despite opt-out")
	}

	st = i.SetEnabled(true)
	if !st.Enabled || !st.Installed {
		t.Fatalf("after opt-in: %+v", st)
	}
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".kpass-install-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}
