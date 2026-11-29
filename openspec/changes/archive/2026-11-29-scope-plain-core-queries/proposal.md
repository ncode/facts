# Limit core discovery for unknown plain queries

## Why

A single missing literal root among requested facts triggers full discovery. An inexpensive query then waits for unrelated disk, package and other host probes, especially on Windows.

## What Changes

For literal queries the planner will select only core descriptors that emit a requested root. A missing or operator-supplied root will never widen core discovery. Requests with wildcards or no query will retain conservative discovery.

## Capabilities

### Modified Capabilities

- `facts-library-api` gains the requirement “Literal roots constrain core discovery”.

## Impact

Check probe counters for missing, mixed and wildcard requests, verify public queries for non-core data and measure fresh CLI processes. Use a Windows host fixture to count probes and repeat the native Windows timing sample when available.
