## Context

An unavailable EC2 endpoint consumed about 400 ms during full discovery on two virtualized operating systems. Failed token negotiation was repeated for metadata and user data.

## Decisions

Keep the negative negotiation result local to the EC2 client created for this discovery. Distinguish definitive unsupported responses and transport failures from retryable server errors and token-required responses. Preserve the existing unauthenticated fallback, token expiration, cancellation, and successful response handling. A fresh discovery starts with fresh state.

## Verification

- Count requests for unreachable, fallback, token-required, expiry, cancellation and fresh-client cases.
- Keep negotiation state and recovery bounded to one discovery.
- Run metadata fixtures and measure unavailable-endpoint latency on a native virtualized target.
