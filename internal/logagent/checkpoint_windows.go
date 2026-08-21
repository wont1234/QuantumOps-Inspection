//go:build windows

package logagent

import (
	"fmt"
	"os"
	"syscall"
)

// fileIdentity returns a platform-specific file identity for Windows.
func fileIdentity(path string, info os.FileInfo) (FileIdentity, error) {
	// For Windows, we need to get the file index and volume serial number
	// which are equivalent to inode and device on Unix-like systems.
	// This requires using Windows-specific syscalls.
	handle, err := syscall.CreateFile(
		syscall.StringToUTF16Ptr(path),
		0, // desiredAccess: 0 for querying file attributes only
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, // securityAttributes
		syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_BACKUP_SEMANTICS, // Required for opening directories
		0, // templateFile
	)
	if err != nil {
		return FileIdentity{}, fmt.Errorf("创建文件句柄失败 %s: %w", path, err)
	}
	defer syscall.CloseHandle(handle)

	var fileInfo syscall.ByHandleFileInformation
	err = syscall.GetFileInformationByHandle(handle, &fileInfo)
	if err != nil {
		return FileIdentity{}, fmt.Errorf("获取文件信息失败 %s: %w", path, err)
	}

	// FileIndex combines nFileIndexHigh and nFileIndexLow
	inode := uint64(fileInfo.FileIndexHigh)<<32 | uint64(fileInfo.FileIndexLow)
	device := uint64(fileInfo.VolumeSerialNumber)

	return FileIdentity{Device: device, Inode: inode}, nil
}