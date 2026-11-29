## Why

Integration fixtures exposed three cases where a valid fact stayed unavailable. A lower-priority map hid a winning scalar, a typed row hid a mixed-key map from the decoder, and a partial bulk filesystem snapshot discarded capacity data for a responsive mount.

## What Changes

Apply source priority to explicit replacements at nested map paths. Normalize mixed-key children inside typed rows for machine output and typed views. Retry missing bulk mount entries within the existing operation budget.

## Capabilities

### Modified Capabilities

- `facts-library-api` covers nested winners and typed row decoding.
- `go-port-supported-platform-facts` covers partial bulk mount snapshots.

## Impact

The changes affect canonical tree assembly, machine-value conversion and the macOS and FreeBSD mount probes. Existing caller and release interfaces stay compatible.
