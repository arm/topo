package term

import "golang.org/x/sys/unix"

func discardTerminalInput(fd uintptr) error {
	// Darwin's FREAD flag limits TIOCFLUSH to input.
	const fileRead = 1

	return unix.IoctlSetPointerInt(int(fd), unix.TIOCFLUSH, fileRead) // #nosec G115 - POSIX file descriptors fit in an int
}
