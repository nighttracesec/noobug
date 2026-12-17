#!/usr/bin/env bash
set -euo pipefail
WORK=/root/noobug-comparison
FIXTURE="$WORK/fixtures"
BIN="$WORK/bin/noobug"
OUT="$WORK/results-20261217-closed-01"
OUT="${1:-$OUT}"
if [[ ! -f "$OUT/exit-codes.tsv" ]]; then echo "capture results not found: $OUT" >&2; exit 19; fi
if [[ -e "$OUT/bench-paired.json" ]]; then echo "refusing to overwrite paired benchmark: $OUT/bench-paired.json" >&2; exit 20; fi
mkdir -p "$OUT/bench-paired/reprozip"
hyperfine --warmup 5 --runs 30 \
  --prepare "rm -f $OUT/bench-paired/noobug.sqlite $OUT/bench-paired/noobug.sqlite-wal $OUT/bench-paired/noobug.sqlite-shm" \
  --export-json "$OUT/bench-paired.json" \
  --command-name direct "cd $FIXTURE && python3 fixture.py success --root $FIXTURE" \
  --command-name noobug "cd $FIXTURE && $BIN capture --db $OUT/bench-paired/noobug.sqlite -- python3 fixture.py success --root $FIXTURE" \
  --command-name strace "cd $FIXTURE && strace -qq -f -o /dev/null python3 fixture.py success --root $FIXTURE" \
  --command-name reprozip-trace "cd $FIXTURE && reprozip trace --overwrite -d $OUT/bench-paired/reprozip/trace python3 fixture.py success --root $FIXTURE"
