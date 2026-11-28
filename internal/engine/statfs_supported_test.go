//go:build darwin || freebsd

package engine

import (
	"math"
	"testing"
)

func TestStatfsBlockBytesClampsOverflow(t *testing.T) {
	got := statfsBlockBytes(^uint64(0), 4096)
	if got != math.MaxInt64 {
		t.Fatalf("statfsBlockBytes() = %d, want math.MaxInt64", got)
	}
}
