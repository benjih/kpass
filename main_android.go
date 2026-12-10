//go:build android

package main

import "C" // required for //export

import (
	"unsafe"

	"github.com/benjih/kpass/internal/kde"
	qt "github.com/mappu/miqt/qt6"
)

// AndroidMain is the real entry point on Android. Qt for Android loads the
// app's main library and calls its C `main`, but Go's c-shared build mode
// cannot export `main`; android/build.sh compiles a tiny stub library whose
// `main` dlopens the Go library and calls this instead, forwarding argv.
//
//export AndroidMain
func AndroidMain(argc C.int, argv **C.char) {
	// argv[0] points into the app's native library directory; Qt derives
	// its plugin search path from it, so it must reach QApplication intact.
	args := make([]string, 0, int(argc))
	for _, arg := range unsafe.Slice(argv, int(argc)) {
		args = append(args, C.GoString(arg))
	}
	if len(args) == 0 {
		args = []string{"kpass"}
	}

	qt.NewQApplication(args)
	kde.SetupKDEAppearance()
	kde.SetupUI("", "")
	qt.QApplication_Exec()
}

// main must exist for package main but is never run in c-shared mode.
func main() {}
