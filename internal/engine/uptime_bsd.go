//go:build freebsd || netbsd || openbsd

package engine

import (
	"time"

	"golang.org/x/sys/unix"
)

func (osHost) nativeUptime() (time.Duration, error) {
	boot, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return 0, err
	}
	sec, nsec := boot.Unix()
	return time.Since(time.Unix(sec, nsec)), nil
}
