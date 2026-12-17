# NOOBUG Local: implementation and closure report

**Date:** 16 December 2026
**Build:** `0.1.0-dev`
**Status:** local experimental prototype; local Git branch `main` has been initialized, with no commits or remotes; no GitHub repository, tag, or release has been created.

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

Windows test source compiles for `windows/amd64`, and the PowerShell acceptance script parses successfully. The final expanded native test suite has **not** run on this machine or a GitHub-hosted runner.

The local execution block was investigated without changing policy. Windows Code Integrity event **3077** at 16 December 2026 17:11:18 reported that `go.exe` attempted to load the generated `noobug.test.exe`, which “did not meet the Enterprise signing level requirements or violated code integrity policy” (policy ID `{0283ac0f-fff1-49ae-ada1-8a933130cad6}`). The Application Control policy remains unchanged. A native Windows Actions run is still required to verify SQLite runtime behavior, ACLs including WAL/SHM, Job Object timeout/descendant handling, Unicode paths, interruption, import/export, and the full suite.

## Performance measurements

The benchmark is exploratory and specific to this WSL2 host, Go toolchain, cache state, and test fixture. It used 30 no-op samples after 3 warmups; 5 samples after 1 warmup for Go test, small Go build, and a 200 ms process; and five 4-process concurrency samples. GNU `time` CPU/RSS figures are coarse for short processes; peak RSS is not a full descendant-tree profile. Node.js was not visible in the isolated unprivileged validation environment, so the optional Node test workload was skipped.

| Workload | Direct p50 / p95 | NOOBUG p50 / p95 |
|---|---:|---:|
| No-op command | 7.68 / 12.93 ms | 32.90 / 40.92 ms |
| Go test fixture | 494.36 / 535.80 ms | 570.09 / 1,111.03 ms |
| Small Go build | 639.71 / 888.54 ms | 483.28 / 583.69 ms |
| 200 ms process | 214.83 / 219.93 ms | 247.81 / 251.71 ms |
| Four concurrent no-op commands, four at once | 7.17 / 7.73 ms | 57.57 / 61.08 ms |

No-op p50 added about 25.21 ms in this sample. The spread between workloads and the small sample sizes mean these numbers are not product-wide overhead guarantees. The captured database family occupied 118,784 bytes after the benchmark workload, approximately 1,673 bytes per captured record including SQLite/schema overhead. The JSON report includes CPU, peak RSS, phase timings, skipped workloads, host details, and measurement limits: [`NOOBUG-benchmark-linux.json`](../../research/NOOBUG-benchmark-linux.json).

## Sentinel CLI review

A fresh local Sentinel CLI scan was run after the workflow and code changes. The host integrity check raised a low-confidence PATH warning. The flagged second PATH entry is a Codex temporary `arg0-windows` directory containing only `.lock`, `apply_patch.bat`, and `applypatch.bat`; both batch shims dispatch to an OpenAI Codex executable whose Authenticode signature verified as valid. This is treated as Codex runtime/tooling noise, with no malicious payload found.

Sentinel also flags `contents: write` in the release publish job as **HIGH**. That permission is used only by the tag-triggered job to create a GitHub release. The build/test jobs have read-only permissions, the publish job does not check out or run repository source, its actions are pinned, it waits at the `github-release` environment, and repository setup instructions require reviewer approval and tag rules before enabling releases. This is a necessary high-impact capability, not a reason to hide the finding; configure the remote environment protections before any tag is pushed.

The `SAST-PROCESS` results correspond to NOOBUG's explicit child-process wrapper and its test fixtures; the command is passed as an argument vector to `exec.Command` without an implicit shell. The low `SAST-NETWORK` results matched identifiers/text such as process `started` and run `status`, not network APIs. Every raw Sentinel result and its separate interpretation is retained in the sibling research report [NOOBUG Sentinel triage](../../research/NOOBUG-sentinel-triage.md). These classifications do not certify the code or dependencies.

## Prepared, not remotely executed

- Five repository YAML files parsed locally; the Windows PowerShell acceptance script passed the PowerShell parser. No GitHub Actions run has occurred, and YAML parsing is not a GitHub workflow-schema validation.
- CI is prepared for Linux tests/race checks and native Windows runtime tests. The Linux job includes `govulncheck`; that hosted workflow has not run yet.
- Release workflow validates SemVer tags, repeats Linux format/module/vet/test/race checks and the native Windows acceptance script, then builds Linux/amd64 and Windows/amd64 archives. It includes third-party notices, emits SHA-256 checksums and an SPDX inventory, and requests GitHub artifact attestations. Prerelease tags publish as prereleases.
- Release publishing is gated on the `github-release` environment. The environment, required reviewer, tag rules, branch protection, labels, topics, and repository settings must be configured after the remote repository is created.
- MIT is selected. The module inventory and original license/notice files are included in `licenses/third-party`; changes to dependencies require a fresh review.
- No GitHub repository, tag, release, push, or deployment was made.

## Remaining gates before a public release

1. Run the full native Windows suite on the authorized Windows runner and inspect the resulting ACL/process tests.
2. Run the prepared GitHub workflow and resolve any workflow-schema or runner-specific failures.
3. Review the diagnostic evidence with an actual developer task. Current synthetic cases do not demonstrate improved diagnosis.
4. Review the high-privilege release permission and configure protected tags plus a required environment reviewer.
5. Recheck dependency licenses and vulnerabilities at the release commit.

NOOBUG is ready for local development and review, not for a stable or production release. No repository was created or published remotely during this work.
