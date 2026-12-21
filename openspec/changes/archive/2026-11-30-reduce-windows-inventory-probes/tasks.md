## 1. Implementation and verification

- [x] 1.1 Cover source-specific selection, complete inventory and partial failures with injected runners.
- [x] 1.2 Reduce subprocess launches while retaining WMI and CIM fallback behavior.
- [x] 1.3 Compare full and scoped values and repeated timings on native Windows.

## Results

Five paired native Windows samples reduced complete packages from 3.56 s to 2.03 s and full discovery from 7.11 s to 5.60 s. Registry and AppX queries fell to 1.67 s and 1.82 s. DMI manufacturer fell from 1.81 s to 89 ms. Complete DMI remained about 1.8 s. Source, DMI and stable full inventory matched between builds. Injected tests cover batch failures and missing sources.
