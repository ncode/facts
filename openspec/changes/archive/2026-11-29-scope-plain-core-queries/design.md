# Limit core discovery for unknown plain queries

## Context

A single missing literal root among requested facts triggers full discovery. An inexpensive query then waits for unrelated disk, package and other host probes, especially on Windows.

## Decisions

Match literal root names against each descriptor's declared outputs. Return the existing unrestricted plan for wildcards and full snapshots. Leave non-core loading, precedence, projection and diagnostics in their existing phases.

## Acceptance and compatibility checks

Check probe counters for missing, mixed and wildcard requests, verify public queries for non-core data and measure fresh CLI processes. Use a Windows host fixture to count probes and repeat the native Windows timing sample when available.

## Validation results

The Windows fixture produced 63 core facts before the fix and only the requested version afterward, with zero command, directory, file or glob probes. On macOS, five fresh CLI processes per case gave a median of 480.6 ms before the change and 4.4 ms afterward for the same version-plus-missing query. A native Windows timing sample for the candidate was unavailable during validation.
