## Why

Inserting thousands of dotted siblings into an inventory repeatedly clones the entire parent map. Profiling attributed more than 99 percent of the measured allocation to these copies.

## What Changes

- Copy an imported map into the fact tree only when the builder first writes to that branch.
- Keep source maps immutable and preserve current collision and precedence rules.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. Existing fact values and output shapes are preserved.

## Impact

Facts discovery or presentation and its regression tests.
