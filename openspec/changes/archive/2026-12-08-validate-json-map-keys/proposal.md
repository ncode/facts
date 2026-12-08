## Why

On Go 1.27 a JSON request can succeed and emit two members named `"1"` for an external YAML mapping containing the integer key `01` and the quoted key `"1"`. Consumers may silently discard either value. Go 1.26 takes a different encoder path and the existing contract test passes.

## What Changes

Apply the mixed-key contract to every selected JSON value, including maps inside sequences. Measure the cost on small and larger ordinary inventories and on valid mixed-key inputs using both toolchains.

## Capabilities

### Modified Capabilities

- `go-port-framework-parity` gains explicit coverage for collisions nested in projected sequences and for queries selecting an unaffected value.

## Impact

Affects JSON presentation and its CLI contract tests. Valid output keeps the existing key spellings, indentation and trailing newline. External fact loading, snapshot lookup and the public API keep their existing contracts.
