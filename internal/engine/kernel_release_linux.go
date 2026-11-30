package engine

import (
	"context"

	"golang.org/x/sys/unix"
)

func (osHost) kernelRelease(ctx context.Context) string {
	if ctx.Err() != nil {
		return ""
	}
	var name unix.Utsname
	if err := unix.Uname(&name); err != nil {
		return ""
	}
	return unix.ByteSliceToString(name.Release[:])
}
