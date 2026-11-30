## Why

Linux kernel version facts come back empty on hosts whose native tooling is outside the trusted command path. An unavailable filesystem can also occupy multiple probe slots during periodic discovery, leaving healthy capacity measurements unavailable.

## What Changes

- Read kernel release from the Linux kernel independently of executable lookup.
- Share an outstanding capacity probe across collectors requesting the same host and mount. Keep each collector’s own deadline and the existing limit on outstanding native calls.
- Retain the Linux fixture corrections and document release fields that a rolling distribution can omit.

## Capabilities

### New Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` covers linux kernel identity and repeated mount collection.
- `facts-schema` covers conditional Linux distribution release fields.

## Impact

Linux kernel and mount probes, cross-platform mount capacity behavior, Linux test fixtures, and the schema and generated supported-fact documentation.
