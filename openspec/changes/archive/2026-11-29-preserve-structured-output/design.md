## Context

A mixed YAML mapping can become a Go-formatted string in YAML output, and HOCON can retype strings. Dotted lookup can also choose between equivalent non-string key spellings in map iteration order.

## Goals

- Keep mixed mappings structured in machine output with consistent collision handling.
- Preserve HOCON strings that resemble other scalar types.
- Make ambiguous dotted lookups deterministic while preserving exact string keys.

## Decisions

Apply machine formats' string-key contract through the existing mixed-map normalization at the rendering boundary. Reject ambiguous normalized keys instead of guessing which value should survive. Dotted lookup continues to prefer an exact string key and treats a collision among fallback spellings as unresolved. Quote HOCON scalar forms that would retype and use the format's JSON-compatible string escaping. Record the corrected output bytes in the machine-output ADR.

## Verification

Use focused regressions for the reported cases and the repository's normal checks for the affected surfaces.
