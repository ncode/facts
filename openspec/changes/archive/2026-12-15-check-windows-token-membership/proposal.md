## Why

Localized group labels omit the English word enabled. Misclassification also prevents collection of privileged SSH inventory.

## What Changes

Windows SHALL determine administrative privilege from enabled membership of the built-in Administrators SID independently of display language.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` gains a requirement for language-independent windows privilege.

## Impact

Deny-only membership cannot grant privilege. Treat a failed membership check as unknown and preserve conservative SSH gating.
