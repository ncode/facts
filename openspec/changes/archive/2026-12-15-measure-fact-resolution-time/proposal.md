## Why

The CLI repeats the duration of the entire discovery for every result. A slow external file makes even a constant version look slow.

## What Changes

With --timing the CLI SHALL attribute elapsed time to the source or resolver producing each presented fact, preserving line format and output order.

## Capabilities

### Modified Capabilities

- `facts-cli-option-contract` gains a requirement for resolver-specific timing output.

## Impact

Avoid global timing state, duplicate probes or serializing workers. Use zero for results without measured work. Group timings can overlap and must not be summed.
