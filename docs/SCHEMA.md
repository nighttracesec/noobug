# Evidence schema version 1

NOOBUG uses SQLite tables for local queries and exports one execution as a versioned JSON envelope. The JSON envelope is canonicalized only by Go's deterministic struct field encoding for this schema version; it is not RFC 8785 JCS.

## Run record

| Field | Meaning |
|---|---|
| `id` | Random UUIDv4 created locally. |
| `schema_version` | Evidence schema version, currently `1`. |
| `status` | `running`, `success`, `failure`, `spawn_failed`, `interrupted`, `abandoned`, or `unknown`. |
| `created_at`, `started_at`, `ended_at` | UTC timestamps. `ended_at` is absent if no completion was observed. |
| `duration_ms` | Observed wrapper duration when the wrapper records completion. |
| `platform`, `architecture` | Go runtime's host identifiers. |
| `executable` | Sanitized executable basename; never the full argv. |
| `argument_count` | Count only; argument values are not retained. |
| `pid`, `process_started_id`, `system_boot_id` | Direct child identity used during reconciliation. Linux boot ID is host-specific. |
| `controller_pid`, `controller_started_id`, `controller_boot_id` | Wrapper identity recorded before starting the child; PID is paired with process creation identity to avoid confusing a reused PID with the original wrapper. |
| `exit_code` | Observed exit code; absent if not known. |
| `workspace_identity_sha256` | HMAC-SHA-256 using a local random key; export omits that key. The name is fixed for v1 even though the value is keyed. |
| `repository_commit`, `repository_dirty` | Git metadata if safe read-only queries complete within their time limit. |
| `process_coverage` | Text declaring the process observation method and its limits. |
| `process_observations` | Sampled process identity and basename entries with timestamps and certainty. |
| `result_certainty` | `observed`, `inferred`, or `unknown`. |
| `controller_missing`, `recovery_note` | Reconciliation evidence; not proof of why a controller stopped. If the child remains alive after the wrapper vanishes, status stays `running`; the wrapper does not kill a detached child. |
| `error_code` | A small internal classification, not a raw command or environment value. |

## Relations

`run_relations` links a run to its previously recorded execution in the same local workspace identity. The relation has type `previous_in_workspace` and certainty `inferred`; temporal adjacency does not mean one execution caused another.

## Export integrity

`payload_sha256` is SHA-256 of the payload's compact JSON encoding for this schema version. Import recomputes it before insertion. The digest is not a digital signature. External relation IDs may refer to records that are not in a single-run export; the import keeps those references as external graph edges.

The CLI rejects import files larger than 64 MiB, duplicate JSON object keys,
unknown JSON fields, and nesting deeper than 128 levels. It parses the file
before opening the SQLite insert transaction and never uses an imported path to
write a file. Imported relation edges are retained only when they touch the
imported run ID.

## Database

SQLite `user_version=1` records the migration level. Prepared statements are used for data values. Migrations, indexes, WAL, `synchronous=FULL`, `busy_timeout`, and foreign-key checks are configured by the store. A future schema change must increment the migration version and maintain import compatibility explicitly.
