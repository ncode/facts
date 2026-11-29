# Preserve HOCON keys and YAML scalar types

## Why

The bare HOCON key include is parsed as a directive. YAML currently emits integral floats as integers, nonfinite numbers as strings and native timestamps in a spelling consumers read as text.

## What Changes

HOCON will encode a literal include object key as a quoted key. YAML will emit float values and time values using spellings that decode to their corresponding scalar types, including integral floats, infinities, NaN and signed zero.

## Capabilities

### Modified Capabilities

- `go-port-framework-parity` gains the requirement “Machine output preserves reserved keys and native scalars”.

## Impact

Test selected output through the CLI contract and parse with YAML and HOCON readers. Include negative infinity, negative zero and nested object keys.
