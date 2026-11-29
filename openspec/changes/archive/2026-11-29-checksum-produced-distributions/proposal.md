## Why

A single-family distribution build creates its requested archive and then fails while checksumming a missing archive type. Wildcard discovery can also include leftover archives from earlier builds of the same version.

## What Changes

- Build SHA256SUMS from the archive names created by that invocation.
- Support Linux-only and Windows-only target selections in a fresh directory and exclude earlier archives in a reused directory.

## Capabilities

### New Capabilities

### Modified Capabilities

- `go-port-distribution-and-cutover` covers checksum manifests for selected archives.

## Impact

The dist target, release manifest tests, and changelog. The default release matrix and artifact filenames retain their existing contract.
