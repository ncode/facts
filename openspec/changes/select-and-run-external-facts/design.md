## Context

The loader visits directories in configured order and entries in descending filename order. It interleaves eligibility, cache reads and loading. Default directory precedence also depends on directory position.

## Goals / Non-Goals

Support global selection and custom execution independently. Keep environment facts separate. Leave output format and public error classification to the next change.

## Decisions

- Proposed `WithExternalSelector` receives the discovery context and a private copy of eligible source descriptors (absolute path and kind). Each descriptor carries an opaque ID unique to this discovery. Return IDs or an error. Resolve IDs against the original candidate list, reject duplicates and unknown or stale IDs, and execute in original order. Sorting the copy cannot change identity. Never execute a path supplied by the callback. Exactly-one selection is a short callback.
- Disabled external loading skips both callbacks. Otherwise call the selector once even for zero candidates. With selection enabled, enumerate once, retain directory position and the chosen loader, and collapse repeated cleaned absolute paths at first occurrence. Missing directories stay optional. Other enumeration failures prevent selection over an incomplete set. Recheck cancellation after selection and before each load. Without a selector, preserve current traversal.
- Proposed `WithExternalExecutor` accepts a function shaped like `func(context.Context, ExternalSource, io.Writer, io.Writer) error`. Give it the selected executable path and kind, including PowerShell. Static files stay in the engine. Reject nil or repeated callbacks of the same kind at construction.
- The parent context budgets the collection. Apply the existing 30-second per-command deadline and separate 1 MiB stream limits. Cancel on overflow and reject output even when a runner ignores write errors. A custom runner must stop promptly, reap children, prevent recursive execution and finish writes before returning. It must leave the writers open. Process runners must bound pipe draining after child exit, deadline or cancellation and fail on incomplete output. Demonstrate this with Go’s command wait delay in the example.
- Select before cache lookup. Bypass both source and named caches for custom executor results because file identity cannot identify runner behavior. Skip reads before dispatch and exclude those results from both cache write paths and final named substitution. Keep unrelated cache use unchanged.

## Risks / Trade-offs

Selection identifies a path, not immutable file contents. Callers must trust directory ownership. A context cannot forcibly stop arbitrary Go callbacks. Callbacks must support concurrent discoveries and avoid retaining per-call resources.
