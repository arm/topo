package term

import "golang.org/x/sys/windows"

func discardTerminalInput(fd uintptr) error {
	return windows.FlushConsoleInputBuffer(windows.Handle(fd))
}
