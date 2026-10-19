//go:build linux && amd64

package index

import (
	"syscall"
	"unsafe"
)

const (
	statxSyscall = 332
	statxBtime   = 0x00000800

	atSymlinkNoFollow = 0x100
)

type statxTimestamp struct {
	seconds     int64
	nanoseconds uint32
	reserved    int32
}

type statxData struct {
	mask           uint32
	blockSize      uint32
	attributes     uint64
	links          uint32
	uid            uint32
	gid            uint32
	mode           uint16
	spare          uint16
	inode          uint64
	size           uint64
	blocks         uint64
	attributesMask uint64
	atime          statxTimestamp
	btime          statxTimestamp
	ctime          statxTimestamp
	mtime          statxTimestamp
	rdevMajor      uint32
	rdevMinor      uint32
	devMajor       uint32
	devMinor       uint32
	mountID        uint64
	dioAlign       uint32
	dioOffsetAlign uint32
	spare3         [12]uint64
}

func birthtimeMillis(filename string, fallback float64) float64 {
	path, err := syscall.BytePtrFromString(filename)
	if err != nil {
		return fallback
	}
	var data statxData
	directory := ^uintptr(99)
	_, _, callErr := syscall.Syscall6(
		statxSyscall,
		directory,
		uintptr(unsafe.Pointer(path)),
		atSymlinkNoFollow,
		statxBtime,
		uintptr(unsafe.Pointer(&data)),
		0,
	)
	if callErr != 0 || data.mask&statxBtime == 0 {
		return fallback
	}
	return float64(data.btime.seconds)*1000 + float64(data.btime.nanoseconds)/1e6
}
