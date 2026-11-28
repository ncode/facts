## ADDED Requirements

### Requirement: Metadata requests stay on the configured provider endpoint

Production EC2, GCE, and Azure clients SHALL reject HTTP redirects and use a bounded lifetime for idle connections. Provider timeouts, cancellation, and validation of response headers SHALL apply to normal requests.

#### Scenario: A metadata server returns a redirect

- **WHEN** a configured metadata endpoint returns an HTTP redirect
- **THEN** the client MUST issue zero follow-up requests and handle the response as unavailable metadata

#### Scenario: Discovery repeatedly runs on a provider host

- **WHEN** a long-running application performs repeated metadata discovery against an endpoint that keeps connections open
- **THEN** metadata connections MUST be reusable and unused connections MUST close within a finite idle timeout

### Requirement: BSD inventory byte counts are independent of integer width

FreeBSD, OpenBSD, and NetBSD memory, swap, disk, and partition byte counts SHALL preserve representable sizes across release architectures. Byte multiplication and capacity calculation MUST handle large values without integer overflow. CI SHALL execute representative sizing fixtures on a 32-bit runtime.

#### Scenario: BSD inputs exceed the native signed integer range

- **WHEN** 32-bit fixture execution represents a 3 GiB FreeBSD memory total and a 16 GiB GEOM disk or partition
- **THEN** the emitted byte counts MUST be 3221225472 and 17179869184, respectively
- **AND** 32-bit OpenBSD and NetBSD memory, partition, and swap fixtures MUST report their full byte totals with consistent capacity figures
