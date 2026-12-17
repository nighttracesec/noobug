# Capability matrix

Legend: **Observed** means demonstrated in this six-case WSL study; **product capability** means documented/implemented but not necessarily exercised by this corpus; **not demonstrated** means this study provides no evidence for the claim.

| Capability | Direct run | NOOBUG | strace 6.19 | ReproZip 1.3.2 |
|---|---|---|---|---|
| Child exit status | Observed | Observed and persisted | Observed in trace/command result | Observed; trace command returned fixture status |
| Fixture stdout/stderr | Observed live | Passed through, not persisted | Passed through, not persisted | Preserved plus ReproZip notices/warnings |
| Execution history after exit | None by default | Observed in SQLite | Only if trace files are retained by caller | Trace DB/config and optional `.rpz` package |
| Compare runs | Manual | Product capability; `compare` exercised on success/failure records | Manual interpretation/diff | No comparable cross-run history exercised |
| Git state | Not persisted | Product capability, but not tested here because the fixture directory was outside a Git worktree | Not represented by this trace configuration | Not represented by this trace configuration |
| Processes | Not retained | Sampled; child under 250 ms missed in this run | Per-process traces with `-ff`; child created a separate trace | Process table: 1 normally, 2 in child cases |
| File events | Not retained | Not captured | Syscall evidence including missing path/`ENOENT` | Opened-file records and execution error output; exact missing-path packaging was not independently verified |
| Dependency discovery | None | Not captured | Observes accesses, not a dependency manifest | Package identification was enabled; completeness of discovered dependencies was not tested |
| System calls/signals | Not retained | Not captured | Detailed syscall trace | Tracing used internally; package focuses on replay dependencies and files |
| Environment | Available to command, not retained | Values not recorded by default | Not captured by this invocation/configuration | Config has inherited `environ` values; sensitive data risk |
| Persisted result/exit code | Only if separately saved | Yes | In trace/log only if caller retains it | In trace metadata and package context |
| Reconstruct/replay | No | No | No | Package generated; successful replay was not tested here |
| Install/use effort | Already available | Build/CLI plus local DB | Install `strace`, select flags, manage trace files | Python package plus `trace`, review config, `pack`; larger artifacts |

This matrix does not assign a winner score. The tools expose different layers: NOOBUG keeps low-volume structured history; strace records low-level execution events; ReproZip discovers packaging inputs and builds a replay-oriented artifact. More events do not imply better diagnosis.
