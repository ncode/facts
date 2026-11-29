# Reject mismatched fixed array dimensions in typed views

## Why

The JSON decoder silently drops excess elements and pads short input when As targets a fixed-size Go array. The documented error contract promises to detect shape mismatches.

## What Changes

As will return an error and the zero destination value when a source sequence has a different length than its destination fixed array at any decoded depth. Slices will accept variable lengths and custom JSON unmarshallers will retain control of their own representation.

## Capabilities

### Modified Capabilities

- `facts-library-api` gains the requirement “Typed views require exact fixed array lengths”.

## Impact

Cover shorter, longer, exact and zero-length destinations, nested dimensions, variable slices and a custom unmarshaler. Run the root package and full suite.
