## Why

A YAML integer key 01 and a quoted string key 1 normalize to the same member. Encoder support for mixed maps varies across Go releases, allowing consumers to silently discard data.

## What Changes

JSON formatting SHALL reject distinct keys that normalize to the same string before writing any output.

## Capabilities

### Modified Capabilities

- `go-port-framework-fidelity` gains a requirement for unambiguous json member names.

## Impact

Avoid changing the public value tree or other formats. Traversal costs scale with the projected inventory.
