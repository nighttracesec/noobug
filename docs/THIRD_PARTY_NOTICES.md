# Third-party components and licenses

NOOBUG is licensed under MIT; see the repository root `LICENSE`.

The runtime module graph is reviewed as follows:

| Module | Version | License identified |
|---|---:|---|
| `modernc.org/sqlite` | `v1.64.0` | BSD-3-Clause; includes SQLite and third-party notices |
| `modernc.org/libc` | `v1.80.1` | BSD-3-Clause; includes third-party notices |
| `modernc.org/mathutil` | `v1.7.1` | BSD-3-Clause |
| `modernc.org/memory` | `v1.12.1` | BSD-3-Clause and listed subcomponent notices |
| `github.com/dustin/go-humanize` | `v1.1.0` | MIT |
| `github.com/google/uuid` | `v1.6.0` | BSD-3-Clause |
| `github.com/mattn/go-isatty` | `v0.0.24` | MIT |
| `github.com/ncruces/go-strftime` | `v1.1.0` | MIT |
| `github.com/remyoudompheng/bigfft` | `v0.0.0-20230129092748-24d4a6f8daec` | BSD-3-Clause |
| `golang.org/x/sys` | `v0.49.0` | BSD-3-Clause |

The original license files were copied from the checksum-verified Go module
cache into [`licenses/third-party`](../licenses/third-party/). They are included
in release archives through this notice file and the repository license
directories. The `modernc.org/sqlite` and `modernc.org/libc` third-party notice
files are retained in full.

The Go module graph can also contain packages used only to build or test
dependencies. The table describes modules in the application's declared
runtime graph, not every tool installed on a developer or CI machine. `go.mod`
and `go.sum` record module versions and checksums. Re-run license discovery when
the module graph changes and review every new notice before releasing binaries.

No claim of OSI certification, cryptographic validation, or legal review is
implied by this inventory.
