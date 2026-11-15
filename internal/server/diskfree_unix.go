//go:build !windows

package server

import "syscall"

// diskFreeBytes reports the free bytes available to unprivileged writes on the
// volume holding path (statfs Bavail — reserved blocks excluded). Used by the
// storage-migration precheck; errors make the precheck skip the space check
// (best effort, see precheckMigrateTarget).
func diskFreeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}
