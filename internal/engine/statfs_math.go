package engine

import "math"

func statfsBlockBytes(blocks, blockSize uint64) int64 {
	if blocks == 0 || blockSize == 0 {
		return 0
	}
	if blocks > math.MaxInt64/blockSize {
		return math.MaxInt64
	}
	return int64(blocks * blockSize) // #nosec G115 -- product is bounded by math.MaxInt64.
}

func statfsNativeBlockBytes[T ~int64 | ~uint64](blocks T, blockSize uint64) int64 {
	if blocks <= 0 {
		return 0
	}
	return statfsBlockBytes(uint64(blocks), blockSize)
}

func statfsNativeUsedBytes[T ~int64 | ~uint64](blocks, bfree T, blockSize uint64) int64 {
	if blocks <= 0 || bfree < 0 {
		return 0
	}
	return statfsUsedBlockBytes(uint64(blocks), uint64(bfree), blockSize)
}

func statfsUsedBlockBytes(blocks, bfree, blockSize uint64) int64 {
	if bfree >= blocks {
		return 0
	}
	return statfsBlockBytes(blocks-bfree, blockSize)
}
