# NOOBUG Local: implementation and closure report

**Date:** 17 December 2026
**Build:** [`v0.1.0-alpha.1`](https://github.com/nighttracesec/noobug/releases/tag/v0.1.0-alpha.1)
**Status:** experimental public repository at [`nighttracesec/noobug`](https://github.com/nighttracesec/noobug), default branch `main`, MIT licensed. The prerelease is available; no stable release has been created. Linux and Windows CI passed for implementation/workflow commit [`bf20141`](https://github.com/nighttracesec/noobug/commit/bf20141438b2035dd30b0dd109004a1bab384bcd).

## Implemented

- Go CLI for explicit `capture`, `runs`, `inspect`, `compare`, `export`, `import`, `prune`, `doctor`, and `version` operations.
- A committed SQLite `running` row before starting the requested process, followed by observed completion state.
- Recovery based on process creation identity, not PID alone. A live child after controller loss remains `running` with unknown outcome; a child that is no longer present becomes `abandoned` without an invented exit code.
- Linux process groups and Windows Job Objects for commands launched through NOOBUG. Windows creates the child suspended, assigns lifecycle control, and resumes only after assignment; setup failure stops the child before it runs.
- Default local-store protections: Linux directory/database/SQLite sidecars use owner-only permissions; Windows default data directory has a protected ACL for the current user, SYSTEM, and Administrators. Windows exports receive a private ACL. Custom database paths remain user-managed.
- SQLite with prepared statements, schema versioning, WAL, `synchronous=FULL`, integrity checks, and bounded local concurrency.
- Data-minimized records: argument values, environment values, stdout/stderr, file contents, network payloads, and process memory are not stored by default.
- JSON import limits of 64 MiB, duplicate-key rejection, bounded nesting/value counts, unknown-field rejection, schema/digest validation, and no overwrite of an existing run ID.
- A 12-scenario diagnostic fixture corpus and Linux workload benchmark harness.
- MIT license, third-party license notices, contributor/security guidance, Linux and Windows setup guides, CLI/schema/privacy/threat-model documentation, issue forms, Dependabot, repository metadata, pinned-action CI and tag-release workflows.

## Linux/WSL2 validation

The final local validation ran in Ubuntu 26.04.1 on WSL2. The script copied the project into a temporary Linux filesystem and ran tests as the unprivileged `nobody` user.

- `go mod verify`: all modules verified.
- `go test ./...`: passed, including the 12 diagnostic scenarios and SQLite/privacy tests.
- `go test -race ./...`: passed.
- `go vet ./...`: passed.
- Linux CLI build and smoke checks for `version`, `--help`, `capture`, `runs`, and `doctor`: passed.
- SQLite `integrity_check`: `ok`.
- Default directory mode `0700`; main database, WAL, and SHM mode `0600`.
- Marker-based privacy checks found no deliberate argument, environment, path, or output marker in SQLite/WAL/SHM or exported JSON.
- Abrupt-wrapper exercise: while the child was alive, reconciliation reported `running/controller_missing/unknown`; after the child exited, it reported `abandoned/unknown-outcome`.
- Cross-compilation of the Windows CLI and both Windows test binaries succeeded. This is compile validation only, not Windows runtime validation.
- The SPDX 2.3 generator produced 26 package records and 3 relationships; its JSON and references were checked locally.

The synthetic fixtures confirm outcome recording and output pass-through. They do **not** show that NOOBUG identifies the root cause or reduces diagnostic time. See [diagnostic results](DIAGNOSTIC_RESULTS.md).

## Native Windows 11 status

The expanded native suite passed on the GitHub-hosted Windows Server 2025 runner in [CI run 49996245550](https://github.com/nighttracesec/noobug/actions/runs/49996245550), commit `bf20141`. The local execution block remains separate and was investigated without changing policy.

Windows Code Integrity event **3077** at 16 December 2026 17:11:18 reported that `go.exe` attempted to load the generated `noobug.test.exe`, which “did not meet the Enterprise signing level requirements or violated code integrity policy” (policy ID `{0283ac0f-fff1-49ae-ada1-8a933130cad6}`). The Application Control policy remains unchanged. The hosted runner validated SQLite runtime behavior, ACLs including WAL/SHM, Job Object timeout and descendant handling, Unicode paths, interruption, import/export, and native CLI acceptance.

## Performance measurements

The benchmark is exploratory and specific to this WSL2 host, Go toolchain, cache state, and test fixture. It used 30 no-op samples after 3 warmups; 5 samples after 1 warmup for Go test, small Go build, and a 200 ms process; and five 4-process concurrency samples. GNU `time` CPU/RSS figures are coarse for short processes; peak RSS is not a full descendant-tree profile. Node.js was not visible in the isolated unprivileged validation environment, so the optional Node test workload was skipped.

| Workload | Direct p50 / p95 | NOOBUG p50 / p95 |
|---|---:|---:|
| No-op command | 7.68 / 12.93 ms | 32.90 / 40.92 ms |
| Go test fixture | 494.36 / 535.80 ms | 570.09 / 1,111.03 ms |
| Small Go build | 639.71 / 888.54 ms | 483.28 / 583.69 ms |
| 200 ms process | 214.83 / 219.93 ms | 247.81 / 251.71 ms |
| Four concurrent no-op commands, four at once | 7.17 / 7.73 ms | 57.57 / 61.08 ms |

No-op p50 added about 25.21 ms in this sample. The spread between workloads and the small sample sizes mean these numbers are not product-wide overhead guarantees. The captured database family occupied 118,784 bytes after the benchmark workload, approximately 1,673 bytes per captured record including SQLite/schema overhead. The JSON report includes CPU, peak RSS, phase timings, skipped workloads, host details, and measurement limits: [`benchmark-linux-wsl2.json`](benchmarks/benchmark-linux-wsl2.json).

## Sentinel CLI review

A fresh local Sentinel CLI scan was run after the workflow and code changes. The host integrity check raised a low-confidence PATH warning. The flagged second PATH entry is a Codex temporary `arg0-windows` directory containing only `.lock`, `apply_patch.bat`, and `applypatch.bat`; both batch shims dispatch to an OpenAI Codex executable whose Authenticode signature verified as valid. This is treated as Codex runtime/tooling noise, with no malicious payload found.

Sentinel also flags `contents: write` in the release publish job as **HIGH**. That permission is used only by the tag-triggered job to create a GitHub release. The build/test jobs have read-only permissions, the publish job does not check out or run repository source, and its actions are pinned. The public repository has a `github-release` environment requiring approval by `nighttracesec`, restricted to `v*` tags, and a tag ruleset that prevents updates and deletion. This remains a necessary high-impact capability, not a finding to hide.

The `SAST-PROCESS` results correspond to NOOBUG's explicit child-process wrapper and its test fixtures; the command is passed as an argument vector to `exec.Command` without an implicit shell. The low `SAST-NETWORK` results matched identifiers/text such as process `started` and run `status`, not network APIs. These classifications do not certify the code or dependencies.

## GitHub publication and CI

- Public repository: [`nighttracesec/noobug`](https://github.com/nighttracesec/noobug), default branch `main`; GitHub recognizes the MIT license.
- Linux and Windows CI passed on commit `bf20141` in [run 49996245550](https://github.com/nighttracesec/noobug/actions/runs/49996245550). Linux format/module verification, vet, race tests, `govulncheck`, and build passed; native Windows tests and CLI acceptance passed.
- Repository description, topics, and issue labels are configured. Secret scanning, push protection, private vulnerability reporting, Dependabot alerts, and updates are enabled. Actions default token permissions are read-only, and workflows cannot approve pull requests.
- `main` requires pull requests, both CI checks, up-to-date status, and resolved review conversations. Force pushes and deletion are disabled. Approval count is zero so the single repository owner can merge a PR after checks pass.
- The `github-release` environment requires approval by `nighttracesec`, accepts only `v*` tags, and has administrator bypass disabled. A tag ruleset prevents version-tag updates and deletion. The release workflow's `contents: write` permission remains confined to the publish job.
- The first prerelease, [`v0.1.0-alpha.1`](https://github.com/nighttracesec/noobug/releases/tag/v0.1.0-alpha.1), contains Linux/amd64 and Windows/amd64 archives, SHA-256 checksums, SPDX inventories, and GitHub Actions provenance attestations. Both tagged build/test jobs and the required environment approval passed in [release run 49994525382](https://github.com/nighttracesec/noobug/actions/runs/49994525382).
- The tagged run's final `Publish GitHub release` step initially failed because `gh release create` lacked explicit repository context in a checkout-free job. The six assets were then published from that same successful and attested run using an explicit repository. The fix is merged to `main` as `bf20141`; the exact command was exercised outside a Git working tree. GitHub retains the original tagged run's overall `failure` status.
- The module inventory and original license/notice files are included in `licenses/third-party`; dependency changes require a fresh review.

## Remaining limitations

1. The synthetic diagnostic corpus does not establish that NOOBUG improves diagnosis or reduces time to resolution.
2. Windows binaries are not Authenticode-signed; local Windows Application Control blocked execution on the development machine, while native tests passed on the hosted runner.
3. The alpha release workflow's first run remains marked failed because its final publication command lacked repository context; the workflow fix is on `main`, and the assets from that run were published after validation and approval.

NOOBUG is an experimental public project, not a stable or production tool. Its evidence model and reproduction limits are documented in this repository.
