## Why

When MemAvailable is zero the previous estimate adds cached pages back, hiding memory pressure.

## What Changes

Linux SHALL use a measured MemAvailable value including zero and estimate availability only when a valid measurement is unavailable.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` gains a requirement for measured linux available memory.

## Impact

Keep old kernels working with MemFree plus Buffers plus Cached. Leave swap accounting unchanged.
