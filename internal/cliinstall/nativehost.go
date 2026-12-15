package cliinstall

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// NativeHostName must match cli.NativeHostName and the extension.
const NativeHostName = "com.benjih.kpass"

// ExtensionID is the KPass browser extension's ID, fixed by the public key
// in extension/manifest.json. Only this extension may start the native host.
const ExtensionID = "hlajjjhgeckmgkibmankepggbfkenoge"

type nativeHostManifest struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Path           string   `json:"path"`
	Type           string   `json:"type"`
	AllowedOrigins []string `json:"allowed_origins"`
}

func (i *Installer) manifestBytes() []byte {
	b, _ := json.MarshalIndent(nativeHostManifest{
		Name:           NativeHostName,
		Description:    "KPass password manager",
		Path:           i.Dest,
		Type:           "stdio",
		AllowedOrigins: []string{"chrome-extension://" + ExtensionID + "/"},
	}, "", "  ")
	return append(b, '\n')
}

func manifestPath(browserDir string) string {
	return filepath.Join(browserDir, "NativeMessagingHosts", NativeHostName+".json")
}

// manifestIsOurs reports whether path holds a manifest for our host name.
// Anything else at that path (unparseable, another name) is left alone.
func manifestIsOurs(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var m nativeHostManifest
	return json.Unmarshal(b, &m) == nil && m.Name == NativeHostName
}

// registerNativeHosts writes the manifest into every installed browser.
// Browsers that aren't installed (no profile directory) are skipped.
func (i *Installer) registerNativeHosts() error {
	want := i.manifestBytes()
	var errs []error
	for _, dir := range i.BrowserDirs {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		path := manifestPath(dir)
		have, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			errs = append(errs, err)
			continue
		case bytes.Equal(have, want):
			continue
		case !manifestIsOurs(path):
			continue
		}
		if err := writeAtomic(path, want, 0o644); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (i *Installer) unregisterNativeHosts() {
	for _, dir := range i.BrowserDirs {
		if path := manifestPath(dir); manifestIsOurs(path) {
			os.Remove(path)
		}
	}
}

// registeredBrowsers names the browsers whose manifest points at Dest.
func (i *Installer) registeredBrowsers() []string {
	names := []string{}
	for _, dir := range i.BrowserDirs {
		b, err := os.ReadFile(manifestPath(dir))
		if err != nil {
			continue
		}
		var m nativeHostManifest
		if json.Unmarshal(b, &m) == nil && m.Name == NativeHostName && m.Path == i.Dest {
			names = append(names, browserName(dir))
		}
	}
	return names
}

func browserName(dir string) string {
	switch {
	case strings.Contains(dir, "snap/chromium"):
		return "Chromium (snap)"
	case strings.HasSuffix(dir, "google-chrome"):
		return "Chrome"
	case strings.Contains(dir, "google-chrome-"):
		return "Chrome " + strings.TrimPrefix(filepath.Base(dir), "google-chrome-")
	case strings.HasSuffix(dir, "chromium"):
		return "Chromium"
	case strings.Contains(dir, "Brave"):
		return "Brave"
	case strings.Contains(dir, "microsoft-edge"):
		return "Edge"
	case strings.Contains(dir, "vivaldi"):
		return "Vivaldi"
	}
	return filepath.Base(dir)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kpass-install-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
