## Context

The dist loop knows the exact name and format of each archive it produces. The checksum command currently discovers inputs using two globs.

## Goals / Non-Goals

- Support every valid nonempty subset of the configured matrix.
- Produce a manifest that covers the successful invocation’s output precisely.

## Decisions

- Record each archive after successful creation and checksum those names in stable order.
- Invalidate the previous manifest before replacing any archive. Publish a completed manifest through an atomic rename after every selected archive is built and every hash succeeds.
- Verify distinct archive types and a reused output directory with a small packaging test.

## Risks / Trade-offs

- A failed build can leave archives for inspection. It must report failure and must not publish a new partial checksum manifest.
