package app

import (
	"os"
	"syscall"
	"time"
)

func fileCreationTime(_ string, info os.FileInfo) time.Time {
	if attributes, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return time.Unix(0, attributes.CreationTime.Nanoseconds())
	}
	return info.ModTime()
}
