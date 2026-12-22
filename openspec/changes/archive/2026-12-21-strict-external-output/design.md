## Context

Executable decoding currently tries a YAML mapping and falls back to key-value text. Static files have separate loaders. Cache entries can contain already decoded values.

## Goals / Non-Goals

Require a single object when explicitly requested and make library failures actionable. Keep existing static file rules and CLI behavior. Avoid a decoder plugin API.

## Decisions

- Proposed `WithExternalFormat(facts.JSONOnly)` applies after any executor succeeds. Reject unknown or conflicting modes at construction. Repeating the same mode is harmless.
- Decode one JSON object and require EOF after whitespace. Accept an empty object, preserve nested nulls and use the existing JSON number and normalization rules. Reject empty output, top-level null, arrays, scalars and trailing data. Then apply standard fact name and value validation. Reject the entire source on validation failure, including escaped null bytes. Never fall back in strict mode.
- Include the executable decoding policy in both filename cache keys and named origins for built-in execution. Preserve existing compatibility keys and give strict JSON a distinct identity. Never substitute values across policies, including during final named cache application. Preserve TTLs, static caching and the custom executor exemption.
- Use an exported error type with a category and safe source identifier. Preserve errors.Is for context errors and safe causes, and errors.As through joined failures. Use safe categories and identifiers throughout the exposed error chain. Never wrap unsafe parser or callback messages, rejected keys or values. Replace successful stderr content with a generic library warning in both modes. Keep the CLI warning unchanged.
- Ordinary empty discovery remains successful. An exactly-one selector can return a dedicated no-eligible-source sentinel for zero candidates. Other selector refusals are selection errors. Record the first cancellation cause on the command context with distinct causes for local timeout and overflow. Preserve it across cleanup. Join any later parent error separately at discovery completion.

## Risks / Trade-offs

Sanitizing library diagnostics reduces detail for debugging. Document error inspection and the responsibility of custom callbacks for their own logging. Switching policy can cause a cold cache miss. Compatibility-mode static parser skips remain silent.
