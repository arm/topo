package term

import "golang.org/x/sys/unix"

func discardTerminalInput(fd uintptr) error {
	return unix.IoctlSetInt(int(fd), unix.TCFLSH, unix.TCIFLUSH) // #nosec G115 - POSIX file descriptors fit in an int
}
