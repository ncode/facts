## Context

Runtime cache construction reads its own duration parser. The separate TTL-seconds helper covers logging and case folding only in tests and benchmarks.

## Goals / Non-Goals

- Make cache discovery and diagnostics derive from the same parsed TTL.
- Retain TTL precedence, independent entry freshness, and zero-TTL behavior.

## Decisions

- Use a shared checked duration parser and retain the established diagnostic for an unsupported unit.
- Keep invalid entries out of the cache policy. Lowercase unit names and preserve supported aliases and signed range checks.
- Replace test-only parser coverage with assertions against runtime cache construction and the public Engine logger.

## Risks / Trade-offs

- Durations that exceed the representable range must remain invalid.
- The CLI continues to apply its existing error-class log policy.
