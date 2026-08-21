//go:build !windows

package logagent

import (
	"fmt"
	"os"
	"syscall"
)

// fileIdentity returns a platform-specific file identity for Unix.
func fileIdentity(path string, info os.FileInfo) (FileIdentity, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return FileIdentity{}, fmt.Errorf("无法读取文件 inode: %s", path)
	}
	return FileIdentity{Device: uint64(stat.Dev), Inode: uint64(stat.Ino)}, nil
}