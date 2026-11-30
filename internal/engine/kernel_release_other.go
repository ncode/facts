//go:build !linux

package engine

import "context"

func (h osHost) kernelRelease(ctx context.Context) string {
	return h.run(ctx, "uname", "-r")
}
