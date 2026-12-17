# NOOBUG CLI

Use `noobug --help` or `noobug <command> --help` for the installed build's help.

## `capture`

```text
noobug capture [--db PATH] [--timeout DURATION] -- COMMAND [ARG...]
```

Creates and commits a `running` row before starting the named command. Arguments are passed as a native argv vector; no shell is inserted. Stdout and stderr remain attached to the terminal and are not recorded. The child exit code becomes the CLI exit code. An unlaunchable executable is recorded as `spawn_failed` and returns 127. A caught interrupt or timeout records `interrupted`; timeout is opt-in.

```sh
noobug capture -- npm test
noobug capture --timeout 15m -- cargo test
noobug capture -- /bin/sh -c 'make test'
```

On Windows, a shell must be requested explicitly, e.g. `noobug capture -- cmd.exe /d /c "npm test"`.

## `runs`

```text
noobug runs [--db PATH] [--status STATUS] [--since 7d] [--limit N]
```

Supported statuses are `running`, `success`, `failure`, `spawn_failed`, `interrupted`, `abandoned`, and `unknown`. `--since` accepts Go durations such as `24h` and day/week forms such as `7d` or `2w`.

## `inspect`

```text
noobug inspect [--db PATH] RUN_ID
```

Prints one sanitized JSON record, its process observations, and relations. An absent field is unknown or unavailable; it is not inferred to be empty.

## `compare`

```text
noobug compare [--db PATH] RUN_ID_A RUN_ID_B
```

Shows differences between fields NOOBUG actually recorded. A difference is a correlation, not causal proof.

## `export` and `import`

```text
noobug export [--db PATH] [--out FILE] RUN_ID
noobug import [--db PATH] FILE
```

Export writes versioned JSON and a SHA-256 digest over the payload to a temporary file, applies private file permissions where supported, and atomically renames it into place. Import is limited to 64 MiB, rejects duplicate JSON properties, nesting deeper than 128 levels, unknown fields/schema versions, malformed fields, digest mismatch, active `running` records, and duplicate IDs. Imports do not authenticate the exporter; do not trust an export just because its digest matches.

## `prune`

```text
noobug prune [--db PATH] [--older-than 30d]
noobug prune [--db PATH] [--older-than 30d] --apply
```

The default is a dry run. `--apply` removes old non-running records. It does not delete running rows.

## `doctor` and `version`

`doctor` runs SQLite `integrity_check` and reports storage, platform, and capture limitations. `version` prints the NOOBUG build version and target platform.

There is deliberately no `replay`, `record-all`, daemon, or remote-server command in this prototype.
