## Why

Windows full discovery took 7.1 seconds. Packages consumed 3.6 seconds and DMI 1.9 seconds. Registry and AppX inventory each required a PowerShell launch.

## What Changes

Windows inventory will avoid unrelated package sources and DMI classes for eligible leaf queries and reduce redundant PowerShell launches for complete inventory while preserving results from responsive sources.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` covers selective and batched windows inventory.

## Impact

Windows packages and DMI probes, both native CLI and structured library output.
