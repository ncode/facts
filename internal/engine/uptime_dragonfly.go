package engine

import (
	"time"

	"golang.org/x/sys/unix"
)

func (osHost) nativeUptime() (time.Duration, error) {
	var elapsed unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_UPTIME, &elapsed); err != nil {
		return 0, err
	}
	return time.Duration(elapsed.Nano()), nil
}
