// Command kpass-cli is the kpass command-line tool. It is pure Go (no Qt) so
// it can be built statically and run on the host outside the Flatpak sandbox;
// the GUI installs it to ~/.local/bin/kpass. See internal/cli.
package main

import (
	"os"

	"github.com/benjih/kpass/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], cli.DefaultEnv()))
}
