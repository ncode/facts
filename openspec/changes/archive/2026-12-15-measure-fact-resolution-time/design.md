## Context

The CLI repeats the duration of the entire discovery for every result. A slow external file makes even a constant version look slow.

## Goals / Non-Goals

With --timing the CLI SHALL attribute elapsed time to the source or resolver producing each presented fact, preserving line format and output order. Keep existing fact names and output shapes.

## Decisions

Collect elapsed durations at actual work boundaries only when requested. Associate measurements with winning results through projection. A shared resolver or file can have one duration for its outputs. Keep formatting outside measurement.

## Risks / Trade-offs

Avoid global timing state, duplicate probes or serializing workers. Use zero for results without measured work. Group timings can overlap and must not be summed.

## Verification

Check independent and shared sources, projected names and output format. Run the race suite.
