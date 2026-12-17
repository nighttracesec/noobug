# Diagnostic corpus results

**Status:** local synthetic validation; no claim of user-study or root-cause effectiveness.

The Linux/WSL2 run executed all 12 controlled scenarios in `TestDiagnosticCorpus`. It checked ordinary command outcome and output against the same command under NOOBUG, then confirmed the expected minimized record was stored. The suite passed. It also exercised SQLite behavior, concurrent captures, timeout, process sampling and identity-based recovery through the repository's other tests.

## What the comparison establishes

- NOOBUG preserves the observed parent command outcome, including nonzero exit status, spawn failure, and timeout classification.
- It passes fixture stdout/stderr through to the caller without storing those bytes.
- It retains a small record that remains available after the process exits.
- Comparing records can expose recorded differences such as status, platform, executable, commit, duration, and sampled process count.

## What it does not establish

- It does not determine the cause of any fixture failure.
- It does not collect the missing path, dependency graph, environment variable name, socket endpoint, file access decision, or child-specific diagnostics as durable evidence.
- A difference between runs is not evidence that the changed field caused the failure.
- The test corpus does not measure how long a person or coding agent takes to diagnose a bug, or how many attempts are required.
- No real project failure has yet demonstrated that NOOBUG adds diagnostic value beyond ordinary command output and test reports.

Current conclusion: the wrapper and evidence store are functionally testable, but the product's central diagnostic advantage remains **unproven**. The results support continuing a small local prototype; they do not support advertising root-cause analysis or claiming reduced debugging time.

## Platform and privacy coverage

- Linux/WSL2: the corpus ran as an unprivileged `nobody` user against disposable fixtures. Linux permission denial used file mode `000`.
- Windows: the final corpus, ACL, Job Object containment, and CLI acceptance checks passed on the GitHub-hosted Windows runner in [CI run 49996245550](https://github.com/nighttracesec/noobug/actions/runs/49996245550). The tagged release builds also reran native Windows checks in [release run 49994525382](https://github.com/nighttracesec/noobug/actions/runs/49994525382). Local Windows execution remains blocked by Application Control; that policy was not changed or bypassed.
- The protected deny-read ACL fixture passed in the native Windows runner.
- No fixture uses credentials, network services beyond loopback, external endpoints, or personal files.

For the exact scenario matrix, see [the corpus definition](DIAGNOSTIC_CORPUS.md). For measurement methodology and performance, see the [implementation report](IMPLEMENTATION_REPORT.md) and the JSON benchmark artifact.
