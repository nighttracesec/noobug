# NOOBUG Local architecture

## Language choice

The production prototype uses Go for one cross-platform core. Rust was retained as a historical comparison only. The earlier WSL microbenchmark showed Rust faster for its particular tiny wrapper; it did not compare feature-equivalent production code. Go was selected because this implementation needs one distributable CLI for Windows and Linux, standard cross-platform process APIs, SQLite through a maintained pure-Go driver without CGO, and a small number of OS-specific files for process identity and sampling. This is a prototype decision, not a claim that Go is universally safer or faster.

## Execution flow

1. Open the local SQLite database and apply/check its versioned schema.
2. Reconcile older `running` records using process creation identity.
3. Derive a local HMAC workspace identity; retain no raw directory path.
4. Record the wrapper PID plus creation identity, insert `running` in a transaction and commit it.
5. Start the requested executable directly, without a shell wrapper.
6. Attach platform lifecycle controls before observing the child; stream stdout/stderr to the caller unchanged.
7. Sample the process tree every 250 ms while waiting.
8. Commit the final status and sampled process metadata.

## Persistence

`database/sql` uses `modernc.org/sqlite`, prepared statements for parameterized values, migrations tracked with `PRAGMA user_version`, WAL mode, `synchronous=FULL`, a busy timeout, and indexes for recent, status, and workspace lookups. The core's single local database is sufficient for the current CLI; no graph database or server is needed.

Tables:

- `runs`: run lifecycle and minimized evidence.
- `process_observations`: unique `(run_id,pid,process-start-id)` observations.
- `run_relations`: inferred temporal links between executions in one local workspace identity; external endpoints are allowed in single-run exports.
- `store_meta`: schema-local random HMAC key.

## Platform adapters

### Linux

Reads `/proc/<pid>/stat`, `/proc/<pid>/comm`, and the kernel boot ID. `starttime` and boot ID distinguish a live process from a reused PID. A new process group is created for each child so a caught signal can be forwarded to that group. Sampling reads the process table and walks parent PID relationships; very short-lived or hidden descendants can be missed. The default data directory and database use owner-only POSIX permissions. Git metadata queries disable configured `core.fsmonitor` hooks so capture does not invoke a repository-local monitor command.

### Windows

Uses Toolhelp process snapshots and `GetProcessTimes` creation timestamps. The requested child is created suspended, assigned to a Windows Job Object with `KILL_ON_JOB_CLOSE`, and resumed only after assignment. A caught interrupt first requests `CTRL_BREAK_EVENT`; timeout or a child that does not stop within the grace period terminates the job. Closing the job after the root exits also terminates surviving descendants. If job setup fails, the still-suspended child is terminated and the record is `spawn_failed`; NOOBUG does not run it without lifecycle control. The Job Object controls process lifetime but does not make process sampling complete or sandbox the child. The default NOOBUG data directory has a protected ACL for the current user, SYSTEM, and Administrators; custom database paths remain user-managed.

## Failure semantics

- `success`: observed child exit code zero.
- `failure`: child exited nonzero; exit code recorded if available.
- `spawn_failed`: executable could not be started, or Windows lifecycle controls could not be established before the suspended process was resumed.
- `interrupted`: wrapper caught a signal or opted-in timeout and forwarded a termination request.
- `running`: same process identity still appears alive after a controller disappears; NOOBUG marks controller absence but does not control the detached process.
- `abandoned`: saved process identity is no longer present or no longer matches; exact child outcome is unknown.
- `unknown`: process identity was not saved or could not be checked.

These states describe what NOOBUG observed. They do not claim the cause of a wrapper crash.
