#!/usr/bin/env sh
set -eu
go test ./...
go build -o ./noobug ./cmd/noobug
tmp="${TMPDIR:-/tmp}/noobug-script-test-$$.sqlite3"
NOOBUG_DB="$tmp" ./noobug doctor
