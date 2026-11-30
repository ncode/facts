package engine

import (
	"fmt"
	"math"
	"testing"
)

func TestMountpointsFact_largeByteCounts(t *testing.T) {
	const blocks = 4194304
	const blockSize = 4096
	const free = blocks / 2
	mount := mountpointsFact([]mountEntry{{Path: "/fixture"}}, func(string) (mountStat, bool) {
		return mountStat{
			SizeBytes:      statfsNativeBlockBytes(uint64(blocks), blockSize),
			AvailableBytes: statfsNativeBlockBytes(int64(free), blockSize),
			UsedBytes:      statfsNativeUsedBytes(uint64(blocks), uint64(free), blockSize),
		}, true
	})["/fixture"].(map[string]any)
	for name, want := range map[string]string{
		"size_bytes": "17179869184", "available_bytes": "8589934592", "used_bytes": "8589934592",
		"size": "16.00 GiB", "capacity": "50.00%",
	} {
		if got := fmt.Sprint(mount[name]); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	large := statfsBlockBytes(^uint64(0), blockSize)
	if got := filesystemCapacity(large, large); got != "50.00%" {
		t.Errorf("capacity at maximum byte counts = %q, want 50.00%%", got)
	}
}

func TestStatfsBlockBytesRejectsZeroInputs(t *testing.T) {
	t.Parallel()

	if got := statfsBlockBytes(0, 4096); got != 0 {
		t.Fatalf("statfsBlockBytes(zero blocks) = %d, want 0", got)
	}
	if got := statfsBlockBytes(10, 0); got != 0 {
		t.Fatalf("statfsBlockBytes(zero block size) = %d, want 0", got)
	}
}

func TestStatfsBlockBytesClampsOverflowOnAllPlatforms(t *testing.T) {
	t.Parallel()

	if got := statfsBlockBytes(^uint64(0), 4096); got != math.MaxInt64 {
		t.Fatalf("statfsBlockBytes(overflow) = %d, want math.MaxInt64", got)
	}
}

func TestStatfsNativeBlockBytesRejectsNegativeBlocks(t *testing.T) {
	t.Parallel()

	if got := statfsNativeBlockBytes(int64(-1), 4096); got != 0 {
		t.Fatalf("statfsNativeBlockBytes(negative blocks) = %d, want 0", got)
	}
	if got := statfsNativeBlockBytes(int64(7), 512); got != 3584 {
		t.Fatalf("statfsNativeBlockBytes() = %d, want 3584", got)
	}
}

func TestStatfsUsedBlockBytesClampsAfterSubtractingFreeBlocks(t *testing.T) {
	got := statfsUsedBlockBytes(^uint64(0), ^uint64(0)-1, 4096)
	if got != 4096 {
		t.Fatalf("statfsUsedBlockBytes() = %d, want 4096", got)
	}
}

func TestStatfsUsedBlockBytesClampsOverflow(t *testing.T) {
	got := statfsUsedBlockBytes(^uint64(0), 0, 4096)
	if got != math.MaxInt64 {
		t.Fatalf("statfsUsedBlockBytes() = %d, want math.MaxInt64", got)
	}
}

func TestStatfsNativeUsedBytesRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name      string
		blocks    int64
		free      int64
		blockSize uint64
	}{
		{name: "zero blocks", blocks: 0, free: 0, blockSize: 4096},
		{name: "negative blocks", blocks: -1, free: 0, blockSize: 4096},
		{name: "negative free blocks", blocks: 10, free: -1, blockSize: 4096},
		{name: "free blocks exceed total", blocks: 10, free: 12, blockSize: 4096},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := statfsNativeUsedBytes(tt.blocks, tt.free, tt.blockSize); got != 0 {
				t.Fatalf("statfsNativeUsedBytes(%d, %d, %d) = %d, want 0", tt.blocks, tt.free, tt.blockSize, got)
			}
		})
	}
}

func TestStatfsNativeUsedBytesSubtractsFreeBlocks(t *testing.T) {
	if got := statfsNativeUsedBytes(int64(10), int64(3), uint64(4096)); got != 28_672 {
		t.Fatalf("statfsNativeUsedBytes() = %d, want 28672", got)
	}
}
