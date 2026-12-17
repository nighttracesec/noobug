#!/usr/bin/env bash
set -euo pipefail

source_dir="/mnt/c/Users/sleyt/Documents/Codex/2026-12-03/bro-x20/noobug"
validation_root="$(mktemp -d /tmp/noobug-validation.XXXXXX)"
project_dir="$validation_root/project"
home_dir="$validation_root/home"
module_cache="/tmp/noobug-validation-gomod"
build_cache="/tmp/noobug-validation-gocache"

mkdir -p "$project_dir" "$home_dir" "$module_cache" "$build_cache"
cp -a "$source_dir/go.mod" "$source_dir/go.sum" "$source_dir/cmd" "$source_dir/internal" "$source_dir/scripts" "$project_dir/"
chown -R nobody:nogroup "$project_dir" "$home_dir"
chown nobody:nogroup "$validation_root"
chown -R nobody:nogroup "$module_cache" "$build_cache"

runuser -u nobody -- env HOME="$home_dir" GOPATH="$home_dir/go" GOMODCACHE="$module_cache" GOCACHE="$build_cache" PROJECT_DIR="$project_dir" bash -s <<'RUNUSER'
  set -euo pipefail
  cd "$PROJECT_DIR"
  go version
  go mod verify
  go test ./...
  go test -race ./...
  go vet ./...
  mkdir -m 700 -p .tmp
  go build -o .tmp/noobug ./cmd/noobug
  GOOS=windows GOARCH=amd64 go test -c -o .tmp/noobug-core-windows.test.exe ./internal/noobug
  GOOS=windows GOARCH=amd64 go test -c -o .tmp/noobug-cli-windows.test.exe ./cmd/noobug
  GOOS=windows GOARCH=amd64 go build -o .tmp/noobug-windows.exe ./cmd/noobug
  python3 scripts/generate_sbom.py --version 0.1.0-dev --output .tmp/noobug.spdx.json
  python3 - .tmp/noobug.spdx.json <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as stream:
    document = json.load(stream)
if document.get("spdxVersion") != "SPDX-2.3" or not document.get("packages"):
    raise SystemExit("generated SBOM is missing SPDX 2.3 module records")
ids = {package["SPDXID"] for package in document["packages"]}
for relation in document.get("relationships", []):
    if relation["spdxElementId"] not in ids | {"SPDXRef-DOCUMENT"} or relation["relatedSpdxElement"] not in ids:
        raise SystemExit(f"SBOM contains dangling relationship: {relation!r}")
print(f"sbom_packages={len(document['packages'])} sbom_relationships={len(document.get('relationships', []))}")
PY
  ./.tmp/noobug version
  ./.tmp/noobug --help >/dev/null
  crash_db="$PROJECT_DIR/.tmp/controller-crash.sqlite3"
  NOOBUG_DB="$crash_db" ./.tmp/noobug capture -- /bin/sh -c "sleep 5" >/dev/null 2>&1 &
  wrapper_pid=$!
  python3 - "$crash_db" "$wrapper_pid" <<'PY'
import os, signal, sqlite3, sys, time
db, wrapper = sys.argv[1], int(sys.argv[2])
deadline = time.monotonic() + 4
while time.monotonic() < deadline:
    with sqlite3.connect(db, timeout=2) as conn:
        row = conn.execute("SELECT pid FROM runs WHERE status='running' ORDER BY started_at DESC LIMIT 1").fetchone()
    if row and row[0] is not None:
        os.kill(wrapper, signal.SIGKILL)
        break
    time.sleep(0.02)
else:
    try:
        os.kill(wrapper, signal.SIGKILL)
    except ProcessLookupError:
        pass
    raise SystemExit("wrapper did not persist the child identity before timeout")
PY
  set +e
  wait "$wrapper_pid"
  set -e
  NOOBUG_DB="$crash_db" ./.tmp/noobug runs >/dev/null
  python3 - "$crash_db" <<'PY'
import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as conn:
    row = conn.execute("SELECT status,controller_missing,result_certainty,exit_code FROM runs ORDER BY started_at DESC LIMIT 1").fetchone()
if row != ("running", 1, "unknown", None):
    raise SystemExit(f"live orphan classification mismatch: {row!r}")
print("crash_recovery_live_child=running/controller_missing/unknown")
PY
  sleep 5.2
  NOOBUG_DB="$crash_db" ./.tmp/noobug runs >/dev/null
  python3 - "$crash_db" <<'PY'
import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as conn:
    row = conn.execute("SELECT status,result_certainty,exit_code FROM runs ORDER BY started_at DESC LIMIT 1").fetchone()
if row != ("abandoned", "unknown", None):
    raise SystemExit(f"finished orphan classification mismatch: {row!r}")
print("crash_recovery_finished_child=abandoned/unknown-outcome")
PY
  python3 scripts/benchmark_linux.py --noobug .tmp/noobug --out .tmp/benchmark.json
  db="$PROJECT_DIR/.tmp/smoke.sqlite3"
  NOOBUG_DB="$db" ./.tmp/noobug capture -- /bin/sh -c "exit 0"
  NOOBUG_DB="$db" ./.tmp/noobug runs
  NOOBUG_DB="$db" ./.tmp/noobug doctor
  stat -c "database_mode=%a" "$db"
RUNUSER
cp "$project_dir/.tmp/benchmark.json" "$source_dir/../research/NOOBUG-benchmark-linux.json"
