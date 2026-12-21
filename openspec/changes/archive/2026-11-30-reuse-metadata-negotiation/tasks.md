## 1. Implementation and verification

- [x] 1.1 Count requests for unreachable, fallback, token-required, expiry, cancellation and fresh-client cases.
- [x] 1.2 Keep negotiation state and recovery bounded to one discovery.
- [x] 1.3 Run metadata fixtures and measure unavailable-endpoint latency on a native virtualized target.

## Results

Synthetic HTTP fixtures verified one negotiation for unsupported or unreachable endpoints, retries for temporary server errors, token renewal on an authentication challenge, cancellation, and fresh discovery state. Metadata tests passed under the race detector. Five paired FreeBSD samples reduced a metadata query from 424 ms to 324 ms and full discovery from 504 ms to 413 ms with identical checked fields.
