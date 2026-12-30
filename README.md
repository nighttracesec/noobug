# NOOBUG

**Local execution evidence for software development**

[![CI](https://github.com/nighttracesec/noobug/actions/workflows/ci.yml/badge.svg)](https://github.com/nighttracesec/noobug/actions/workflows/ci.yml)
[![Latest prerelease](https://img.shields.io/github/v/release/nighttracesec/noobug?include_prereleases&label=latest%20prerelease)](https://github.com/nighttracesec/noobug/releases/latest)

NOOBUG is an experimental command-line tool that records minimized metadata for commands a developer explicitly starts through it. It keeps a local history after a command exits and lets the developer inspect or compare those records later.

NOOBUG does not claim to identify root causes, capture every system event, or reproduce arbitrary failures. Its current value is retaining a small amount of execution context that would otherwise disappear; whether that context materially improves diagnosis remains under evaluation.

## Project status

- **Stage:** experimental; [the first prerelease](https://github.com/nighttracesec/noobug/releases/tag/v0.1.0-alpha.1) is available. No stable release has been created.
- **Implemented:** Go CLI, local SQLite store, lifecycle records, inspection, comparison, JSON export/import, pruning, integrity checks, partial process sampling, and analysis of supplied stack traces and span events.
- **Linux:** tested locally in Ubuntu 26.04.1 under WSL2 and in GitHub Actions; see the [implementation report](docs/IMPLEMENTATION_REPORT.md) for checks and benchmark limits.
- **Windows:** native tests and CLI acceptance passed on the GitHub-hosted Windows runner in [CI run 49996245550](https://github.com/nighttracesec/noobug/actions/runs/49996245550). Local execution remains blocked by Windows Application Control, whose policy was left unchanged.
- **Not implemented:** deterministic replay, automatic distributed collection, background capture, a server, cloud storage, or automatic code repair. Repository agent skills provide guidance for interpreting evidence.

## Comparative study

NOOBUG was compared with direct execution, `strace`, and ReproZip using six controlled Python scenarios on Ubuntu 26.04.1 under WSL2.

### Median wall time

| Mode | Median |
|---|---:|
| Direct execution | 303 ms |
| NOOBUG | 403 ms |
| `strace` | 974 ms |
| ReproZip trace | 2,855 ms |
| ReproZip packaging | 5,179 ms |

The first four modes used 30 measured repetitions after five warmups in an interleaved Hyperfine run. ReproZip packaging was measured separately with 10 repetitions after two warmups. Its time is not added to trace time.

In this short fixture, NOOBUG added about 100 ms (33%) over direct execution. The tools capture different amounts of information, so these timings are not a general speed or quality ranking. They include startup cost on a single WSL2 machine and are not performance guarantees.

The study demonstrated that NOOBUG keeps structured execution history and supports later inspection and comparison. `strace` captured lower-level evidence such as the failed file syscall and loopback connection attempt. ReproZip recorded process and file information and generated replay-oriented packages; successful replay was not tested. The experiment did not demonstrate improved root-cause identification or reduced debugging time. The [full comparative study](research/tool-comparison/README.md) includes methodology, scenarios, sanitized evidence, results, limitations, and reproduction instructions. Results were produced from NOOBUG commit `6d521fadecb4ff4a5bb7900db619ff4643d08619`.

## Capture flow

```mermaid
flowchart LR
    A[Developer starts an explicit command] --> B[NOOBUG commits a running record]
    B --> C[Start the child without inserting a shell]
    C --> D[Pass stdout and stderr through]
    C --> E[Sample process metadata with stated limits]
    D --> F[Commit observed result to local SQLite]
    E --> F
    F --> G[Inspect or compare runs]
    F --> H[Export minimized JSON]
    H --> I[Validate and import on another local store]
```

## Interruption and recovery

```mermaid
flowchart TD
    A[Committed running record] --> B{NOOBUG controller available?}
    B -->|Yes| C[Continue observing the launched command]
    B -->|No| D{Saved child identity can be checked?}
    D -->|No| E[Mark outcome unknown]
    D -->|Yes, same process is alive| F[Keep running; mark controller missing]
    D -->|No matching live process| G[Mark abandoned; leave exit outcome unknown]
    C --> H[Commit final observed status]
```

Recovery does not guess an exit code and does not terminate a process after the controller disappears. Windows timeout and interrupt handling use a Job Object for commands launched by NOOBUG; process sampling itself remains partial.

## Requirements

- Go 1.26.8 or a compatible Go 1.26 patch release to build from source.
- Windows 11 or Linux for the platform adapters currently exercised.
- SQLite is embedded through `modernc.org/sqlite`; no SQLite server or separately installed SQLite CLI is required.

## Build from source

```sh
go mod verify
go test ./...
go vet ./...
go build -trimpath -o ./noobug ./cmd/noobug
```

On Windows, build a native executable with:

```powershell
go build -trimpath -o .\noobug.exe .\cmd\noobug
```

Use the platform setup guides for details: [Linux](docs/INSTALL_LINUX.md) and [Windows](docs/INSTALL_WINDOWS.md).

## Quick start

```sh
noobug --help
noobug capture -- npm test
noobug runs --since 7d
noobug inspect <run-id>
noobug compare <successful-run-id> <failed-run-id>
noobug diagnose --trace failure.txt <run-id>
noobug trace --events events.jsonl <run-id>
noobug export --out run.json <run-id>
noobug import run.json
noobug doctor
```

The command after `--` is started directly; NOOBUG does not add a shell, expand variables, or reinterpret arguments. Request a shell explicitly when required, for example `noobug capture -- /bin/sh -c 'make test'` or `noobug capture -- cmd.exe /d /c "go test ./..."`.

See [the CLI guide](docs/CLI.md) for existing commands and [diagnosis and agent skills](docs/DIAGNOSIS.md) for trace analysis and its limits.

## Evidence currently retained

- Run ID, start/end times, elapsed duration, status, exit code when observed, platform, and architecture.
- Executable basename and argument count; argument values are discarded.
- Process identity and process observations collected by periodic sampling.
- Git commit and tracked-file clean/dirty state when available. Untracked files are not considered.
- A local HMAC workspace identifier. The random HMAC key stays in SQLite and is not exported.
- Capture coverage and certainty labels.

NOOBUG does not persist command arguments, environment values, stdout/stderr, file contents, network payloads, or process memory by default. Child stdout and stderr are passed through to the caller. Use `capture --stderr-file FILE` to opt in to a separate local stderr file. See [privacy and data handling](docs/PRIVACY.md).

Separate exports from the same local database share the same pseudonymous workspace identifier and can be correlated with each other. The raw workspace path is omitted, but the database stores the HMAC key; this is pseudonymization, not encryption.

## Local storage

Default database paths:

- Windows: `%LOCALAPPDATA%\NOOBUG\evidence.sqlite3`
- Linux: `$XDG_DATA_HOME/noobug/evidence.sqlite3`, or `~/.local/share/noobug/evidence.sqlite3`

Set `NOOBUG_DB` or pass `--db PATH` to use a different database. The default Linux directory and database use mode `0700` and `0600`. The default Windows NOOBUG directory receives a protected ACL for the current user, SYSTEM, and Administrators; exports receive a private ACL on Windows or mode `0600` on Linux. A custom database path is user-managed and should be placed in a directory with appropriate access controls.

NOOBUG does not encrypt the database or exports. Export SHA-256 digests detect accidental changes; they are not signatures and do not prove who created an export.

## Limits

- Process trees are sampled every 250 ms. Short-lived descendants can be missed; the sample is not a complete trace.
- A failure status and a difference between two records do not establish root cause.
- NOOBUG does not record resolved dependencies, file reads, network calls, runtime versions of arbitrary child tools, or internal application state.
- A persisted `running` record can remain unresolved if the controller disappears; reconciliation reports unknown outcomes rather than inventing one.
- There is no `replay` command. A command can depend on external services, time, randomness, scheduling, or data that NOOBUG does not capture.
- The diagnostic corpus uses synthetic fixtures. It checks retention and pass-through behavior; it does not prove that NOOBUG reduces diagnosis time.

Read the [architecture](docs/ARCHITECTURE.md), [schema](docs/SCHEMA.md), [threat model](docs/THREAT_MODEL.md), [diagnostic results](docs/DIAGNOSTIC_RESULTS.md), and [implementation report](docs/IMPLEMENTATION_REPORT.md) before relying on recorded evidence.

## Prerelease downloads

[`v0.1.0-alpha.1`](https://github.com/nighttracesec/noobug/releases/tag/v0.1.0-alpha.1) provides Linux/amd64 and Windows/amd64 archives, SHA-256 checksum files, and an SPDX 2.3 inventory for each platform. The Windows executable is not Authenticode-signed and may be blocked by App Control policies.

The release assets have GitHub Actions SLSA provenance attestations. Verify an archive or SBOM with GitHub CLI, for example:

```sh
gh attestation verify ./noobug_v0.1.0-alpha.1_linux_amd64.tar.gz --repo nighttracesec/noobug
```

The checksum files detect accidental corruption; provenance verifies the producing workflow and artifact digest. Neither makes NOOBUG's local evidence store encrypted or establishes diagnostic effectiveness.

## Repository development

The required Linux and Windows CI checks passed on `main` commit [`bf20141`](https://github.com/nighttracesec/noobug/commit/bf20141438b2035dd30b0dd109004a1bab384bcd) in [run 49996245550](https://github.com/nighttracesec/noobug/actions/runs/49996245550). Linux runs formatting, module verification, vet, race tests, `govulncheck`, and a build; Windows runs native process, SQLite, ACL, and CLI acceptance tests.

The tagged release run [49994525382](https://github.com/nighttracesec/noobug/actions/runs/49994525382) passed both platform build/test jobs and generated attestations, but its final publish step failed because the isolated job had no local Git repository context. The six assets were published from that run after verifying their checksums and provenance. The release workflow now passes the repository explicitly (`bf20141`); that invocation was exercised from outside a Git working tree. The historical tag run remains marked failed because GitHub preserves the original result.

GitHub repository topics, issue labels, branch protection, and release controls are configured and recorded in [`docs/GITHUB_REPOSITORY_SETUP.md`](docs/GITHUB_REPOSITORY_SETUP.md).

## License

NOOBUG is distributed under the [MIT License](LICENSE). Third-party module notices and license review are in [`docs/THIRD_PARTY_NOTICES.md`](docs/THIRD_PARTY_NOTICES.md).
