## Context

When MemAvailable is zero the previous estimate adds cached pages back, hiding memory pressure.

## Goals / Non-Goals

Linux SHALL use a measured MemAvailable value including zero and estimate availability only when a valid measurement is unavailable. Keep existing fact names and output shapes.

## Decisions

Return parse success alongside bytes from the meminfo reader. Reuse existing unit conversion and propagate the measured value into the system memory summary.

## Risks / Trade-offs

Keep old kernels working with MemFree plus Buffers plus Cached. Leave swap accounting unchanged.

## Verification

Check measured zero, positive and missing measurements with injected Linux data.
