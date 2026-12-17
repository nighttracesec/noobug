#!/usr/bin/env bash
set -u
set -o pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(git -C "$SCRIPT_DIR/../../.." rev-parse --show-toplevel)"
WORK="${HOME}/noobug-comparison"
FIXTURE="$WORK/fixtures"
BIN="$WORK/bin/noobug"
OUT="${1:-$WORK/results-$(date -u +%Y%m%dT%H%M%SZ)}"
PUBLIC="$REPO/research/tool-comparison"
if [[ -e "$OUT" ]]; then echo "refusing to reuse capture directory: $OUT" >&2; exit 19; fi
mkdir -p "$OUT" "$OUT/raw" "$OUT/noobug" "$OUT/reprozip" "$OUT/strace" "$OUT/direct" "$PUBLIC/results"
chmod 700 "$OUT" "$OUT/raw" "$OUT/noobug" "$OUT/reprozip" "$OUT/strace" "$OUT/direct"
test -f "$FIXTURE/fixture.py" || { echo 'missing fixture'; exit 20; }
test -x "$BIN" || { echo 'missing NOOBUG binary'; exit 21; }
test -f "$FIXTURE/data.txt" || { echo 'missing fixture input'; exit 22; }
test -f "$FIXTURE/denied.txt" || { echo 'missing permission fixture'; exit 23; }
cases=(success missing-file children child-fails env-missing loopback-refused)
printf 'case\texpected\tdirect\tnoobug\tstrace\treprozip_trace\treprozip_pack\n' > "$OUT/exit-codes.tsv"
printf 'case\tmode\texit_code\n' > "$OUT/results.csv"

for case in "${cases[@]}"; do
  expected=0
  case "$case" in missing-file) expected=2;; child-fails) expected=7;; env-missing) expected=3;; loopback-refused) expected=4;; esac
  set +e
  (cd "$FIXTURE" && python3 fixture.py "$case" --root "$FIXTURE") > "$OUT/direct/$case.stdout" 2> "$OUT/direct/$case.stderr"
  direct=$?
  set -e
  if [[ "$direct" -ne "$expected" ]]; then echo "direct fixture mismatch $case expected=$expected actual=$direct"; exit 30; fi
  printf '%s\tdirect\t%s\n' "$case" "$direct" >> "$OUT/results.csv"

  set +e
  (cd "$FIXTURE" && "$BIN" capture --db "$OUT/noobug/$case.sqlite" -- python3 fixture.py "$case" --root "$FIXTURE") > "$OUT/noobug/$case.stdout" 2> "$OUT/noobug/$case.stderr"
  noobug=$?
  set -e
  "$BIN" runs --db "$OUT/noobug/$case.sqlite" --limit 1 > "$OUT/noobug/$case.runs.txt" 2>&1
  if [[ "$noobug" -ne "$expected" ]]; then echo "NOOBUG fixture mismatch $case expected=$expected actual=$noobug"; exit 31; fi
  printf '%s\tnoobug\t%s\n' "$case" "$noobug" >> "$OUT/results.csv"

  set +e
  (cd "$FIXTURE" && strace -ff -tt -T -s 160 -o "$OUT/strace/$case.trace" python3 fixture.py "$case" --root "$FIXTURE") > "$OUT/strace/$case.stdout" 2> "$OUT/strace/$case.stderr"
  traced=$?
  set -e
  if [[ "$traced" -ne "$expected" ]]; then echo "strace fixture mismatch $case expected=$expected actual=$traced"; exit 32; fi
  printf '%s\tstrace\t%s\n' "$case" "$traced" >> "$OUT/results.csv"

  trace_dir="$OUT/reprozip/$case/trace"
  mkdir -p "$OUT/reprozip/$case"
  set +e
  (cd "$FIXTURE" && reprozip trace --overwrite -d "$trace_dir" python3 fixture.py "$case" --root "$FIXTURE") > "$OUT/reprozip/$case/trace.stdout" 2> "$OUT/reprozip/$case/trace.stderr"
  rztrace=$?
  set -e
  rzpack=not_run
  if [[ -f "$trace_dir/config.yml" && -f "$trace_dir/trace.sqlite3" ]]; then
    set +e
    reprozip pack -d "$trace_dir" "$OUT/reprozip/$case/$case.rpz" > "$OUT/reprozip/$case/pack.stdout" 2> "$OUT/reprozip/$case/pack.stderr"
    rzpack=$?
    set -e
  fi
  if [[ "$rztrace" -eq "$expected" && "$rzpack" -eq 0 ]]; then
    printf '%s\treprozip\t%s\n' "$case" "$rztrace" >> "$OUT/results.csv"
  else
    printf '%s\treprozip_trace=%s_pack=%s\n' "$case" "$rztrace" "$rzpack" >&2
  fi
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$case" "$expected" "$direct" "$noobug" "$traced" "$rztrace" "$rzpack" >> "$OUT/exit-codes.tsv"
done

printf 'fixture_sha256\t'; sha256sum "$FIXTURE/fixture.py" | cut -d' ' -f1
printf 'input_sha256\t'; sha256sum "$FIXTURE/data.txt" | cut -d' ' -f1
printf 'noobug_sha256\t'; sha256sum "$BIN" | cut -d' ' -f1
python3 --version 2>&1
"$BIN" version
strace -V | head -n 1
reprozip --version

cp "$OUT/exit-codes.tsv" "$PUBLIC/results/exit-codes.tsv"
cp "$OUT/results.csv" "$PUBLIC/results/results.csv"
echo "CAPTURE_DIR=$OUT"
