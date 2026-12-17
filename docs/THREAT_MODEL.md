# Threat model

## Assets

- Local execution metadata and Git identifiers.
- Local SQLite records and the workspace identity HMAC key.
- Integrity of imported/exported evidence.
- The developer's running command and child processes.

## Trust boundaries

- The developer chooses the command after `capture --`; that command is arbitrary code and is not sandboxed by NOOBUG.
- SQLite and export files may be copied, corrupted, replaced, or supplied by another person.
- Process snapshots are OS observations and may be incomplete or inaccessible.
- A process may outlive the wrapper. Reconciliation identifies liveness only when the OS exposes a matching creation identity.

## Mitigations implemented

- No implicit shell: the selected executable and argv are passed to `exec.Command`.
- A minimal `running` row is committed before child creation.
- SQLite query values use placeholders/prepared statements; import rejects unsupported schema, duplicate JSON properties, excessive nesting and size, invalid statuses, malformed observations, tampered digest, and duplicate run IDs.
- Database symlink paths are rejected and non-regular SQLite files refused.
- Linux default storage is restricted to user-only POSIX modes. Windows applies a protected DACL to the default NOOBUG directory and exports; custom database paths remain user-managed.
- Argument values, environment values, standard output/error, file contents, network data, and memory are not persisted.
- Process identity includes creation time; Linux also checks boot identity. A PID alone never marks a process as the same run.
- Reconciliation never kills a process or guesses its exit code.

## Residual risks and limitations

- A local attacker running as the same account can read or alter the SQLite file, including its HMAC key. The database has no cryptographic authenticity or encryption.
- LocalAppData ACLs are inherited and not rewritten. Users who select a shared custom path must inspect its ACL themselves.
- Symlink checks are not an OS-level no-follow open and have a small check/open race. Keep the data directory private.
- An arbitrary captured command can perform any action available to the user, including network access, data modification, or launching other processes. NOOBUG is a recorder, not a sandbox or malware scanner.
- Linux and Windows process trees are periodically sampled and can miss short-lived children. Windows Job Objects terminate surviving descendants when the job closes, but this is process lifecycle control, not isolation; job assignment may be restricted by a host policy. If setup fails, the suspended command is terminated instead of resumed.
- Imported evidence can contain dishonest claims even if the digest is valid; the digest detects changes only when compared with the included payload and is not signed.
- Existing databases created outside NOOBUG may have broader permissions. NOOBUG refuses symlinks but does not recursively repair all existing parent ACLs.

## Out of scope

Remote storage, multi-user authorization, secrets capture, packet capture, filesystem syscall tracing, memory capture, universal replay, process isolation, and automatic remediation.
