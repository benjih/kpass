package main

import (
	"fmt"
	"os"

	"github.com/benjih/kpass/internal/agent"
	"github.com/benjih/kpass/internal/args"
	"github.com/benjih/kpass/internal/bridge"
	"github.com/benjih/kpass/internal/cliinstall"
	"github.com/benjih/kpass/internal/kde"
	"github.com/benjih/kpass/internal/runtime"
	"github.com/benjih/kpass/internal/version"
	qt "github.com/mappu/miqt/qt6"
)

func init() {
	// Qt reads QT_PLUGIN_PATH and XDG_DATA_DIRS before QApplication starts.
	runtime.SetupRuntimeEnvironment()
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--version" {
			fmt.Println("kpass", version.String())
			return
		}
	}

	filePath, fillHost := args.ParseInitialArg(os.Args[1:])

	// If KPass is already running (e.g. a kpass://fill link was clicked),
	// bring that window forward instead of opening a second one. Only the
	// same build's socket is checked, so a dev build still starts alongside
	// an installed Flatpak.
	if filePath == "" {
		if c, err := agent.DialPath(agent.ServerSocketPath()); err == nil {
			req := agent.Request{Op: agent.OpShow}
			if fillHost != "" {
				req.URL = "https://" + fillHost
			}
			_, err := c.Do(req)
			c.Close()
			if err == nil {
				return
			}
		}
	}

	// Install or refresh ~/.local/bin/kpass from the Flatpak bundle. Runs in
	// the background so a slow disk never delays the window appearing.
	if inst := cliinstall.Shared(); inst != nil {
		go func() {
			if st := inst.Sync(); st.Message != "" && !st.Installed {
				fmt.Fprintln(os.Stderr, "kpass: command-line tool:", st.Message)
			}
		}()
	}

	qt.NewQApplication(os.Args)
	kde.SetupKDEAppearance()
	kde.SetupUI(filePath, fillHost)
	qt.QApplication_Exec()
	bridge.StopAgent()
}
