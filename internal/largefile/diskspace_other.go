//go:build !darwin && !linux && !windows

package largefile

// Other systems have no portable disk-space query. Save skips only this
// unknown-space error, still reporting real query/I/O errors on supported OSes.
func freeBytes(string) (uint64, error) { return 0, errDiskSpaceUnknown }
