# Linux installation and validation

Build with Go 1.26 or later:

```sh
go build -o ./noobug ./cmd/noobug
```

Default storage is `$XDG_DATA_HOME/noobug/evidence.sqlite3` or `~/.local/share/noobug/evidence.sqlite3`. New directories are created with mode `0700`; database, WAL, SHM, and exported files use `0600` where the filesystem supports POSIX modes.

```sh
./noobug --help
./noobug capture -- go test ./...
./noobug runs --since 7d
./noobug doctor
```

NOOBUG gives each child command a new process group to forward an interrupt/termination signal to the captured tree. Sampling reads `/proc`; containers, PID namespaces, permissions, and process lifetime can reduce visibility. Run on a Linux filesystem for meaningful permission tests. WSL files stored under `/mnt/c` do not have native Linux permission semantics.

Run `scripts/test-linux.sh` from the project root for the Linux test suite and build check.
