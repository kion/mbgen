package app

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// fileCreationTime returns the time of the last change if the file system doesn't store the creation time.
func fileCreationTime(path string, info os.FileInfo) time.Time {
	var stat unix.Statx_t
	err := unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_BTIME, &stat)
	if err != nil || stat.Mask&unix.STATX_BTIME == 0 {
		return info.ModTime()
	}
	return time.Unix(stat.Btime.Sec, int64(stat.Btime.Nsec))
}
