## Context

The YAML library decodes mappings with non-string keys into dynamic maps. JSON output currently marshals these maps directly. Symbol normalization strips a colon prefix and overwrites entries in map iteration order. The YAML formatter has its own plain-scalar rules.

## Goals / Non-Goals

- Give identical accepted YAML input identical output.
- Preserve the queried value and its type across supported machine formats.

## Decisions

- Give a literal YAML key priority over its symbol alias when both normalize to the same key.
- Share the existing typed-decode JSON conversion with CLI rendering where a dynamic mapping must be represented in JSON. Convert compatible keys to strings and return a clear error for collisions. Ordinary string-keyed inventories use the direct JSON encoder.
- Quote YAML strings whose plain rendering loses whitespace or resolves to a different YAML type. Keep existing byte-format fixtures and add parsed round-trip assertions.

## Risks / Trade-offs

- JSON cannot represent two different keys with the same string form. An explicit error prevents silent data loss.
- Supported YAML scalars can retain their existing spelling where round-trip semantics are already correct.
- ADR-0019 records the intentional change to YAML quoting for strings that parsers would otherwise reinterpret.
