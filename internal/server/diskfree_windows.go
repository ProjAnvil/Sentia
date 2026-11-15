//go:build windows

package server

import "golang.org/x/sys/windows"

// diskFreeBytes reports the free bytes available on the volume holding path
// (GetDiskFreeSpaceEx's lpFreeBytesAvailable — the unprivileged-user figure,
// matching statfs Bavail on unix). Used by the storage-migration precheck;
// errors make the precheck skip the space check (best effort, see
// precheckMigrateTarget).
func diskFreeBytes(path string) (uint64, error) {
	var free, total, avail uint64
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &avail); err != nil {
		return 0, err
	}
	return free, nil
}
