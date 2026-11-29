# Respect dotted paths inside typed fact rows

## Why

Go registrations can provide slices or arrays of string-keyed typed maps. An indexed field currently disappears from dotted lookup while the same disabled field remains visible in parent reads.

## What Changes

Snapshot lookups and disable rules will traverse string-keyed Go maps inside registered sequences, including named string keys and named map types. Masking will preserve sibling entries, positions and caller-owned data.

## Capabilities

### Modified Capabilities

- `fact-disable-controls` gains the requirement “Typed row fields participate in dotted traversal”.

## Impact

Exercise public Value and As queries with named keys, a disabled mixed-case field, an unaffected row and unchanged registered input.
