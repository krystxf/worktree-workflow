//go:build darwin || linux

package tty

import (
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/mattn/go-isatty"
	"golang.org/x/sys/unix"
)

// DiscardLateColorReply reads and drops a late reply to the background color
// query that Bubble Tea sends at start-up. Call it first in main.
//
// It runs only when termenv sent the query: stdout is a terminal, the process
// is in the foreground, and TERM is not screen, tmux or dumb.
func DiscardLateColorReply() {
	// termenv sends no query when CI is set.
	if os.Getenv("CI") != "" {
		return
	}
	term := os.Getenv("TERM")
	if strings.HasPrefix(term, "screen") || strings.HasPrefix(term, "tmux") || strings.HasPrefix(term, "dumb") {
		return
	}

	// termenv reads the replies from stdout, so this does the same.
	fd := int(os.Stdout.Fd()) //nolint:gosec // file descriptors fit in an int
	if !isatty.IsTerminal(uintptr(fd)) || !isForeground(fd) {
		return
	}

	saved, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return
	}
	// Turn off echo, so that the late reply is not printed.
	quiet := *saved
	quiet.Lflag &^= unix.ECHO | unix.ICANON
	quiet.Cc[unix.VMIN] = 1
	quiet.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, ioctlSetTermios, &quiet); err != nil {
		return
	}
	defer unix.IoctlSetTermios(fd, ioctlSetTermios, saved) //nolint:errcheck

	// A signal ends the process without running the defer above.
	// Restore the terminal first, so that it does not stay without echo.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, unix.SIGINT, unix.SIGTERM, unix.SIGHUP)
	stop := make(chan struct{})
	defer func() {
		signal.Stop(signals)
		close(stop)
	}()
	go func() {
		select {
		case sig := <-signals:
			_ = unix.IoctlSetTermios(fd, ioctlSetTermios, saved)
			code := 1
			if n, ok := sig.(unix.Signal); ok {
				code = 128 + int(n)
			}
			os.Exit(code)
		case <-stop:
		}
	}()

	if _, err := os.Stdout.WriteString(fenceQuery); err != nil {
		return
	}

	f := newFence(time.Now(), os.Getenv("TERM_PROGRAM") == "vscode")
	buf := make([]byte, 256)
	for !f.done() {
		wait := time.Until(f.deadline())
		if wait <= 0 || !waitForData(fd, wait) {
			return
		}
		n, err := unix.Read(fd, buf)
		if err != nil || n == 0 {
			return
		}
		f.add(time.Now(), buf[:n])
	}
}

func isForeground(fd int) bool {
	pgrp, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil {
		return false
	}
	return pgrp == unix.Getpgrp()
}

// waitForData reports if fd has data to read before the timeout ends.
func waitForData(fd int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		tv := unix.NsecToTimeval(time.Until(deadline).Nanoseconds())
		var readfds unix.FdSet
		readfds.Set(fd)
		n, err := unix.Select(fd+1, &readfds, nil, nil, &tv)
		if err == unix.EINTR {
			continue
		}
		return err == nil && n > 0
	}
}
