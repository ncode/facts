## ADDED Requirements

### Requirement: Mountpoint capacity collection respects discovery deadlines

Linux, macOS/Darwin, and FreeBSD mount capacity probes SHALL have bounded latency and bounded in-flight work. Mount identity and successfully collected facts SHALL remain usable when capacity is unavailable. Successful measurements SHALL retain the platform's existing byte and capacity semantics.

#### Scenario: One filesystem does not answer

- **WHEN** a mount capacity probe fails to complete within its budget
- **THEN** discovery MUST finish the remaining eligible work while its context is active and return any known mount identity
- **AND** the unavailable size, used, available, and capacity fields MUST be omitted
- **AND** repeated discoveries MUST keep outstanding probe work within a finite limit

#### Scenario: Discovery is cancelled during a capacity probe

- **WHEN** the caller cancels discovery or its deadline expires while a probe is pending
- **THEN** discovery MUST return promptly with its collected partial results and an error matching the context error
