# Privacy and data handling

NOOBUG is local-first. It has no account, telemetry, remote API, cloud storage, or automatic upload. The capture policy avoids collecting sensitive values instead of collecting them and trying to redact them later.

## Persisted fields

The current schema stores run identity and timestamps, duration, status and exit code, operating system and architecture, executable basename, argument count, PID/process start identity, sampled process IDs and basenames, Git commit and clean/dirty state when available, capture coverage, and result certainty.

The workspace path is not stored. A random 32-byte local HMAC key is stored in `store_meta`; a keyed digest of the cleaned working directory is saved in runs so this local database can relate executions without exporting the raw path. The HMAC key is not part of exported evidence. Exports from the same database carry the same pseudonymous workspace digest and can therefore be linked to one another; the digest does not reveal the path by itself. Digests from separate installations are not comparable. The local database also contains the HMAC key, so this mechanism is not protection from someone who can read the database. Git dirty state checks tracked files only; untracked files are intentionally not inspected.

## Not stored by default

- Argument values or full command lines.
- Environment variable names or values.
- Stdout/stderr contents.
- File names accessed by the process or file contents.
- Network addresses, requests, or responses.
- Memory dumps, credentials, or secrets.

The command executable basename may itself disclose a tool name. Git commit IDs are public identifiers in many repositories but can reveal project context. Process IDs and names may also be sensitive in a shared environment. Export only the record you intend to share.

## Storage permissions

Linux creates its default data directory with mode `0700` and database, WAL, SHM, and export files with mode `0600`. Custom database paths do not cause NOOBUG to change existing parent-directory permissions; choose a private parent directory for a custom path. Windows applies a protected DACL to the default NOOBUG directory, granting Full Control to the current user, SYSTEM, and Administrators, and applies a private DACL to exported files. Custom database paths are user-managed. The Windows ACL acceptance test checks the created directory and database on a native runner.

SQLite is not encrypted at rest. Anyone who can read the database can access its stored metadata and the local workspace HMAC key. Use disk encryption and operating-system account controls for data-at-rest protection.

## Limits

No automatic redaction is needed for fields the current capture path does not collect. However, this does not make the database universally safe to share: stored identifiers and process names can be sensitive. Export uses SHA-256 only to detect accidental payload changes. It provides no authenticity, confidentiality, or non-repudiation.
