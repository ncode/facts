## Why

An unavailable kernel release can leave an undocumented null `os.release` in the structured tree.

## What Changes

Omit the conditional OS release fact when the uname probe produces no version on DragonFly BSD, NetBSD, OpenBSD, or macOS.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` covers unavailable release data.

## Impact

Discovery and schema conformance on systems that read the release from uname.
