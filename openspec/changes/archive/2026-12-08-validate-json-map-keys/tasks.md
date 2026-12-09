## 1. Reproduce and measure

- [x] 1.1 Exercise a nested collision and an unaffected query at the CLI boundary. Confirm the failure on Go 1.27.
- [x] 1.2 Add valid mixed-key and larger nested JSON formatter cases. Capture repeated baselines on Go 1.26 and 1.27.

## 2. Restore the contract

- [x] 2.1 Enforce the collision check during JSON presentation and update the changelog.
- [x] 2.2 Verify the CLI cases on both toolchains, compare measurements and run the repository checks.
