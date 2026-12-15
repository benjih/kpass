// Package cliinstall copies the bundled kpass command-line tool out of the
// Flatpak onto the host as ~/.local/bin/kpass, so commands like `kpass run`
// execute on the host instead of inside the sandbox.
//
// Rules:
//   - It only writes the destination if nothing is there, or the file there is
//     a kpass CLI binary (identified by its embedded Go build info, without
//     executing it). Anything else is left untouched and reported as a conflict.
//   - Writes are atomic (temp file + rename), so a running `kpass run` and a
//     crash mid-copy are both safe.
//   - The file is only rewritten when its contents differ from the bundled copy.
//   - Users can opt out; opting out removes the binary if it is ours.
package cliinstall

import (
	"bytes"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// CLIPackage is the main package path of the CLI binary, as recorded in its
// build info. It is how an existing destination file is recognised as ours.
const CLIPackage = "github.com/benjih/kpass/cmd/kpass-cli"

// Status describes the installer state for the UI.
type Status struct {
	Supported bool   `json:"supported"`
	Enabled   bool   `json:"enabled"`
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
	Message   string `json:"message"`
	// Browsers lists where the browser extension's native host is registered.
	Browsers []string `json:"browsers"`
}

// Installer manages one bundled-binary → destination installation, plus the
// browser native messaging registrations that point at it.
type Installer struct {
	Source         string // bundled CLI binary
	Dest           string // install location on the host
	DisabledMarker string // presence of this file means the user opted out
	// BrowserDirs are browser profile roots (e.g. ~/.config/google-chrome).
	// The native host is registered in each one that exists.
	BrowserDirs []string

	mu sync.Mutex
}

// Default returns the installer for this process, or nil when the CLI should
// not be auto-installed (anything but a Flatpak build that bundles it).
func Default() *Installer {
	if _, err := os.Stat("/.flatpak-info"); err != nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	src := filepath.Join(filepath.Dir(exe), "kpass-cli")
	if _, err := os.Stat(src); err != nil {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	return &Installer{
		Source:         src,
		Dest:           filepath.Join(home, ".local", "bin", "kpass"),
		DisabledMarker: filepath.Join(cfg, "kpass", "cli-install-disabled"),
		BrowserDirs:    DefaultBrowserDirs(home),
	}
}

// DefaultBrowserDirs lists the Chromium-family profile roots on Linux for
// browsers installed natively (not as Snaps or Flatpaks, which can't start
// native hosts on the host). Note
// that $XDG_CONFIG_HOME inside the Flatpak is app-private, so these are
// spelled out relative to the real home directory.
func DefaultBrowserDirs(home string) []string {
	var dirs []string
	for _, rel := range []string{
		".config/google-chrome",
		".config/google-chrome-beta",
		".config/google-chrome-unstable",
		".config/chromium",
		".config/BraveSoftware/Brave-Browser",
		".config/microsoft-edge",
		".config/vivaldi",
		".config/net.imput.helium",
		// Not the snap Chromium: its confinement blocks running programs
		// under ~/.local and connecting to sockets in /run/user/*/app.
	} {
		dirs = append(dirs, filepath.Join(home, rel))
	}
	return dirs
}

var (
	defaultOnce sync.Once
	defaultInst *Installer
)

// Shared returns a process-wide Default() installer (nil if unsupported).
func Shared() *Installer {
	defaultOnce.Do(func() { defaultInst = Default() })
	return defaultInst
}

// Enabled reports whether the user has not opted out.
func (i *Installer) Enabled() bool {
	_, err := os.Stat(i.DisabledMarker)
	return errors.Is(err, fs.ErrNotExist)
}

// Sync installs or updates the CLI if enabled. It is safe to call on every
// launch: when the installed copy is already current it only reads files.
func (i *Installer) Sync() Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.Enabled() {
		return i.statusLocked(nil)
	}
	return i.statusLocked(i.installAll())
}

// SetEnabled records the user's choice and installs or removes the CLI.
func (i *Installer) SetEnabled(enabled bool) Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	if enabled {
		if err := os.Remove(i.DisabledMarker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return i.statusLocked(err)
		}
		return i.statusLocked(i.installAll())
	}
	if err := os.MkdirAll(filepath.Dir(i.DisabledMarker), 0o755); err != nil {
		return i.statusLocked(err)
	}
	if err := os.WriteFile(i.DisabledMarker, nil, 0o644); err != nil {
		return i.statusLocked(err)
	}
	i.unregisterNativeHosts()
	return i.statusLocked(i.uninstall())
}

// Status reports the current state without changing anything.
func (i *Installer) Status() Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.statusLocked(nil)
}

// ErrConflict means the destination exists and is not a kpass CLI binary.
var ErrConflict = errors.New("exists and was not installed by KPass; leaving it alone")

// installAll installs the CLI, then registers it as the browser extension's
// native host. Registration only happens once the binary is ours, so a
// manifest never points at someone else's file.
func (i *Installer) installAll() error {
	if err := i.install(); err != nil {
		return err
	}
	return i.registerNativeHosts()
}

func (i *Installer) install() error {
	want, err := os.ReadFile(i.Source)
	if err != nil {
		return err
	}
	have, err := os.ReadFile(i.Dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Fresh install.
	case err != nil:
		return err
	case !isOurs(i.Dest):
		return ErrConflict
	case bytes.Equal(have, want):
		return nil // already current
	}

	dir := filepath.Dir(i.Dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kpass-install-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(want); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), i.Dest)
}

func (i *Installer) uninstall() error {
	if _, err := os.Lstat(i.Dest); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if !isOurs(i.Dest) {
		return nil // not ours to remove
	}
	return os.Remove(i.Dest)
}

// isOurs reports whether path is a regular file built from CLIPackage.
func isOurs(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	info, err := buildinfo.ReadFile(path)
	return err == nil && info.Path == CLIPackage
}

func (i *Installer) statusLocked(err error) Status {
	st := Status{
		Supported: true,
		Enabled:   i.Enabled(),
		Path:      tildePath(i.Dest),
	}
	st.Installed = isOurs(i.Dest)
	st.Browsers = i.registeredBrowsers()
	switch {
	case errors.Is(err, ErrConflict):
		st.Message = fmt.Sprintf("%s %v", st.Path, err)
	case err != nil:
		st.Message = err.Error()
	case !st.Enabled:
		// Nothing to say.
	case st.Installed:
		st.Message = fmt.Sprintf("Installed at %s. Make sure %s is on your PATH.",
			st.Path, filepath.Dir(st.Path))
		if len(st.Browsers) > 0 {
			st.Message += " Browser extension support is set up for " + strings.Join(st.Browsers, ", ") + "."
		}
	case fileExists(i.Dest):
		st.Message = fmt.Sprintf("%s %v", st.Path, ErrConflict)
	}
	return st
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func tildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
			return "~/" + rest
		}
	}
	return p
}
