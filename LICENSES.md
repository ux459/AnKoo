# License boundaries

[简体中文](LICENSES.zh.md)

The combined AnKoo application is distributed under AGPL-3.0. Independently
implemented modules may have their own licenses, as identified by their
directory-level license files and source headers.

| Component | License | Notes |
| --- | --- | --- |
| Main application and OS distribution | AGPL-3.0 | Combined product license |
| DSH-Go-derived runtime and bridge | AGPL-3.0 | Planned reuse; preserve upstream notices and source attribution |
| `modules/agent` | AGPL-3.0 | Planned AnKoo Agent integration layer |
| `modules/engine`, `modules/ui` | MIT | Independently implemented reusable modules |
| `modules/als` | MIT | Planned independently implemented reusable module |
| Termux PRoot runtime binaries | GPL-2.0-only | Built from pinned Termux packages; notices are embedded in the APK |
| Debian root filesystem | Per-package | Debian package copyright files remain in the root filesystem |
| Flutter dependencies | Per-package | Flutter's generated `NOTICES.Z` is included in the APK |

The build pins Termux PRoot package versions and hashes. Do not remove or replace
the generated `runtime/licenses` assets without updating the APK's third-party
notices.
