package discord

import (
	"context"
	"os"
	"strconv"

	"golang.org/x/sys/windows"
)

// maxPipes is how many Discords (stable, PTB, Canary) number their pipes,
// from 0.
const maxPipes = 10

func dial(context.Context) (conn, error) {
	for n := range maxPipes {
		// Overlapped, else a read waiting on the pipe holds up every write,
		// and there are no deadlines.
		f, err := os.OpenFile(`\\.\pipe\discord-ipc-`+strconv.Itoa(n), os.O_RDWR|windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return f, nil
		}
	}
	return nil, errNotRunning
}
