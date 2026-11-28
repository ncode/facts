//go:build darwin || freebsd

package engine

import "golang.org/x/sys/unix"

// statMountpoint resolves filesystem size, available, and used bytes for a
// mount on darwin/freebsd. Their syscall.Statfs_t has no f_frsize field; f_bsize
// is already the fundamental block size there, so block counts are multiplied by
// f_bsize. The Linux implementation lives in statfs_linux.go and uses f_frsize.
func statMountpoint(path string) (mountStat, bool) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return mountStat{}, false
	}
	return nativeMountStat(stat), true
}

func (osHost) cachedMountpointStats() map[string]mountStat {
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || count <= 0 {
		return nil
	}
	stats := make([]unix.Statfs_t, count)
	count, err = unix.Getfsstat(stats, unix.MNT_NOWAIT)
	if err != nil || count <= 0 {
		return nil
	}
	mounts := make(map[string]mountStat, min(count, len(stats)))
	for _, stat := range stats[:min(count, len(stats))] {
		if stat.Bsize != 0 {
			mounts[unix.ByteSliceToString(stat.Mntonname[:])] = nativeMountStat(stat)
		}
	}
	return mounts
}

func nativeMountStat(stat unix.Statfs_t) mountStat {
	blockSize := uint64(stat.Bsize)
	sizeBytes := statfsNativeBlockBytes(stat.Blocks, blockSize)
	availableBytes := statfsNativeBlockBytes(stat.Bavail, blockSize)
	usedBytes := statfsNativeUsedBytes(stat.Blocks, stat.Bfree, blockSize)
	return mountStat{SizeBytes: sizeBytes, AvailableBytes: availableBytes, UsedBytes: usedBytes}
}
