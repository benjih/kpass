//go:build android

package bridge

import (
	"fmt"

	qt6 "github.com/mappu/miqt/qt6"
)

// qfileStorage routes database I/O through QFile. On Android the system file
// picker returns content:// URIs, which Go's os package cannot open but Qt's
// Android content file engine can.
type qfileStorage struct{}

func (qfileStorage) ReadFile(path string) ([]byte, error) {
	f := qt6.NewQFile2(path)
	defer f.Delete()
	if !f.Open(qt6.QIODeviceBase__ReadOnly) {
		return nil, fmt.Errorf("open %s: %s", path, f.ErrorString())
	}
	defer f.Close()
	return f.ReadAll(), nil
}

// WriteFile truncates and rewrites the document in place. content:// URIs
// have no sibling directory to stage a temp file in, so the temp+rename used
// on desktop is not available; the database is fully encoded before this is
// called, so only an I/O failure mid-write can leave a partial file.
func (qfileStorage) WriteFile(path string, data []byte) error {
	f := qt6.NewQFile2(path)
	defer f.Delete()
	if !f.Open(qt6.QIODeviceBase__WriteOnly | qt6.QIODeviceBase__Truncate) {
		return fmt.Errorf("open %s for writing: %s", path, f.ErrorString())
	}
	n := f.Write2(data)
	flushed := f.Flush()
	f.Close()
	if n != int64(len(data)) || !flushed {
		return fmt.Errorf("write %s: %s", path, f.ErrorString())
	}
	return nil
}

func init() {
	manager.SetStorage(qfileStorage{})
}
