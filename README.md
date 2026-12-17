# NOOBUG

**Local execution evidence for software development**

[![CI](https://github.com/nighttracesec/noobug/actions/workflows/ci.yml/badge.svg)](https://github.com/nighttracesec/noobug/actions/workflows/ci.yml)

NOOBUG is an experimental command-line tool that records minimized metadata for commands a developer explicitly starts through it. It keeps a local history after a command exits and lets the developer inspect or compare those records later.

NOOBUG does not claim to identify root causes, capture every system event, or reproduce arbitrary failures. Its current value is retaining a small amount of execution context that would otherwise disappear; whether that context materially improves diagnosis remains under evaluation.

## Project status

- **Stage:** experimental local prototype; no public release has been created.
- **Implemented:** Go CLI, local SQLite store, lifecycle records, inspection, comparison, JSON export/import, pruning, integrity checks, and partial process sampling.
- **Linux:** tested in Ubuntu 26.04.1 under WSL2; see the implementation report for the exact checks and benchmark.
- **Windows:** Go binaries compile natively. A previous native run exercised the Windows ACL and Job Object tests, but the expanded final suite still needs a repeatable authorized runner result. The prepared GitHub Actions workflow is not yet run because this repository has not been created remotely.
- **Not implemented:** replay, background capture, network/file tracing, a server, cloud storage, agent integration, or automatic code repair.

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
noobug export --out run.json <run-id>
noobug import run.json
noobug doctor
```

The command after `--` is started directly; NOOBUG does not add a shell, expand variables, or reinterpret arguments. Request a shell explicitly when required, for example `noobug capture -- /bin/sh -c 'make test'` or `noobug capture -- cmd.exe /d /c "go test ./..."`.

See [the CLI guide](docs/CLI.md) for every command, its exit behavior, and examples.

## Evidence currently retained

- Run ID, start/end times, elapsed duration, status, exit code when observed, platform, and architecture.
- Executable basename and argument count; argument values are discarded.
- Process identity and process observations collected by periodic sampling.
- Git commit and tracked-file clean/dirty state when available. Untracked files are not considered.
- A local HMAC workspace identifier. The random HMAC key stays in SQLite and is not exported.
- Capture coverage and certainty labels.

NOOBUG does not persist command arguments, environment values, stdout/stderr, file contents, network payloads, or process memory by default. Child stdout and stderr are passed through to the caller but not saved. See [privacy and data handling](docs/PRIVACY.md).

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

## Repository development

CI is prepared for native Linux and Windows test runs. Linux also runs `go test -race`; the release workflow is tag-gated and prepares archives, SHA-256 checksums, an SPDX module inventory, and GitHub artifact attestations. These workflows are not evidence of a passing run until this local project is published and the workflows execute.

GitHub repository topics, issue labels, branch-protection settings, and setup steps are documented in [`docs/GITHUB_REPOSITORY_SETUP.md`](docs/GITHUB_REPOSITORY_SETUP.md). No remote repository, settings, release, or tag has been created.

## License

NOOBUG is distributed under the [MIT License](LICENSE). Third-party module notices and license review are in [`docs/THIRD_PARTY_NOTICES.md`](docs/THIRD_PARTY_NOTICES.md).
