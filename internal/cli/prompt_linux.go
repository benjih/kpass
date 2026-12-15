//go:build linux

package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// promptPassword asks for the master password on the controlling terminal
// (not stdin, which may be a pipe feeding a template) with echo disabled.
func promptPassword(dbPath string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", errors.New("no terminal available to prompt for the master password")
	}
	defer tty.Close()

	fd := tty.Fd()
	var old syscall.Termios
	if err := ioctl(fd, syscall.TCGETS, &old); err != nil {
		return "", fmt.Errorf("reading terminal state: %w", err)
	}
	noEcho := old
	noEcho.Lflag &^= syscall.ECHO
	noEcho.Lflag |= syscall.ICANON | syscall.ISIG
	if err := ioctl(fd, syscall.TCSETS, &noEcho); err != nil {
		return "", fmt.Errorf("disabling echo: %w", err)
	}
	defer ioctl(fd, syscall.TCSETS, &old)

	fmt.Fprintf(tty, "Master password for %s: ", dbPath)
	line, err := bufio.NewReader(tty).ReadString('\n')
	fmt.Fprintln(tty)
	if err != nil && line == "" {
		return "", fmt.Errorf("reading password: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func ioctl(fd uintptr, req uintptr, t *syscall.Termios) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(t))); e != 0 {
		return e
	}
	return nil
}
