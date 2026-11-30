## Why

The Linux route fallback assumes a gateway is present. Mount filtering treats sibling path prefixes as special mount trees, and the partition probe misreads hex-escaped labels.

## What Changes

- Read the interface after the route's dev token.
- Filter the proc and sys mount trees at directory boundaries.
- Decode hexadecimal escapes from lsblk pair output.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `go-port-supported-platform-facts` gains coverage for the affected behavior.

## Impact

Facts discovery or presentation and its regression tests.
