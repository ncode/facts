## Why

Disable rules act on individual fact paths. Shared registered maps can lose data outside the named path, and typed collections can retain disabled values.

## What Changes

- Copy only the containers along a disabled path so an independent path to a shared value remains intact.
- Support indexed lookup and masking on typed Go arrays and slices, retaining the position of every element.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `fact-disable-controls` gains coverage for the affected behavior.

## Impact

Facts discovery or presentation and its regression tests.
