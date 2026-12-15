//go:build !windows

package logagent

import "os"

func openTailFile(path string) (*os.File, error) {
	return os.Open(path)
}
