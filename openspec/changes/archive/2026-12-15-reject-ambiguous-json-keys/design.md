## Context

A YAML integer key 01 and a quoted string key 1 normalize to the same member. Encoder support for mixed maps varies across Go releases, allowing consumers to silently discard data.

## Goals / Non-Goals

JSON formatting SHALL reject distinct keys that normalize to the same string before writing any output. Keep existing fact names and output shapes.

## Decisions

Validate the projected value through the shared JSONValue traversal before marshaling. Keep errors wrapped by the formatter so the CLI exits through its usual failure path.

## Risks / Trade-offs

Avoid changing the public value tree or other formats. Traversal costs scale with the projected inventory.

## Verification

Exercise the CLI collision contract and nested valid JSON on both supported toolchain versions.
