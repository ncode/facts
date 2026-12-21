## Context

Windows full discovery took 7.1 seconds. Packages consumed 3.6 seconds and DMI 1.9 seconds. Registry and AppX inventory each required a PowerShell launch.

## Decisions

Carry Windows package source and DMI field selection through the query planner when the output can be narrowed safely. For full collection, batch compatible PowerShell queries and retain independent source parsing, architecture normalization, output encoding, WMI fallback and handling of partial results. Retain separate execution where bounded failure recovery requires it.

## Verification

- Cover source-specific selection, complete inventory and partial failures with injected runners.
- Reduce subprocess launches while retaining WMI and CIM fallback behavior.
- Compare full and scoped values and repeated timings on native Windows.
