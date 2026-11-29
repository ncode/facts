## Why

External YAML can yield different values from identical input, cause JSON rendering to fail, or lose string contents when rendered back to YAML.

## What Changes

- Define stable precedence for YAML symbol aliases that normalize to a literal key.
- Support JSON rendering of accepted nested YAML mappings through explicit key conversion and collision detection.
- Preserve exact string contents and types when YAML output is parsed.

## Capabilities

### New Capabilities

### Modified Capabilities

- `go-port-framework-parity` covers consistent external YAML normalization and machine-format output.

## Impact

Structured external fact normalization, JSON rendering and typed decoding, YAML formatting, and CLI contract tests.
