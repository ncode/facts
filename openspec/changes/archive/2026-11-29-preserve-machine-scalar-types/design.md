# Preserve HOCON keys and YAML scalar types

## Context

The bare HOCON key include is parsed as a directive. YAML currently emits integral floats as integers, nonfinite numbers as strings and native timestamps in a spelling consumers read as text.

## Decisions

Handle the reserved keyword at the existing HOCON key formatter. Keep numeric and temporal decisions local to the YAML scalar formatter. Preserve string quoting, output order, nesting, existing timestamp input normalization and the other formats. Document intentional output byte changes.

## Acceptance and compatibility checks

Test selected output through the CLI contract and parse with YAML and HOCON readers. Include negative infinity, negative zero and nested object keys.
