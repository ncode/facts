## Why

An embedded collector may require one JSON object and need to distinguish execution failures from invalid output. Compatibility decoding accepts other formats and some diagnostics currently include raw command output.

## What Changes

Add an opt-in JSON-only executable output policy and inspectable, sanitized library errors. This part of #37 builds on the external selection and execution contract.

## Capabilities

### New Capabilities

### Modified Capabilities

- `facts-library-api` gains strict executable decoding and external error classification, policy-specific caching and sanitized library diagnostics.
- `go-port-framework-parity` preserves CLI warning text while allowing safe library messages.

## Impact

Affects library options, decoding, diagnostics and cache isolation. Keep CLI compatibility, static file formats and default executable format detection.
