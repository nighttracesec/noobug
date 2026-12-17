# NOOBUG tool comparison

This is a local research study, not product documentation or a release. It compares one pinned NOOBUG build, strace, and ReproZip on six controlled Python scenarios in Ubuntu 26.04.1/WSL2.

## Final outputs

- [STATUS.md](STATUS.md): completion status and tested scope.
- [METHODOLOGY.md](METHODOLOGY.md): pinned environment, capture, and measurement protocol.
- [SCENARIOS.md](SCENARIOS.md): six fixtures and expected outcomes.
- [RESULTS.md](RESULTS.md): six-case run results and evidence.
- [CAPABILITY_MATRIX.md](CAPABILITY_MATRIX.md): observed and documented capabilities.
- [PERFORMANCE.md](PERFORMANCE.md): paired timing and resource measurements.
- [DECISION.md](DECISION.md): engineering recommendation and limits.
- [comparison-results.json](results/comparison-results.json): machine-readable outcomes, benchmark summary, versions, and fixture/tool hashes.
- [Sanitized evidence excerpts](evidence/strace-excerpts.md): actual trace fragments with host paths removed.
- [Evidence checksums](evidence/SHA256SUMS): hashes for the excerpts available in this repository.

## Reproduce

From Ubuntu WSL with Go 1.26.8, Python 3.14.4, strace, ReproZip 1.3.2, and hyperfine installed:

```sh
cd /path/to/noobug
mkdir -p "$HOME/noobug-comparison/bin" "$HOME/noobug-comparison/fixtures"
go build -o "$HOME/noobug-comparison/bin/noobug" ./cmd/noobug
cp research/tool-comparison/fixtures/fixture.py "$HOME/noobug-comparison/fixtures/"
printf 'synthetic fixture input\n' > "$HOME/noobug-comparison/fixtures/data.txt"
printf 'synthetic permission fixture\n' > "$HOME/noobug-comparison/fixtures/denied.txt"
chmod 000 "$HOME/noobug-comparison/fixtures/denied.txt"
set -o pipefail
CAPTURE_DIR=$(bash research/tool-comparison/scripts/run-closed-study.sh | tail -n 1 | cut -d= -f2-)
bash research/tool-comparison/scripts/run-paired-benchmark.sh "$CAPTURE_DIR"
python3 research/tool-comparison/scripts/analyze-study.py "$CAPTURE_DIR"
python3 research/tool-comparison/scripts/collect-private-hashes.py "$CAPTURE_DIR"
python3 research/tool-comparison/scripts/validate-results.py
```

The capture script refuses to overwrite an existing run directory and prints its path as `CAPTURE_DIR=...`; pass that path to the analysis and hash-index scripts. Keep that output directory private: raw syscall traces, ReproZip config databases, packages, and child output can reveal host paths and inherited environment values. Private artifacts are not part of this repository; the public study includes sanitized excerpts instead.

The captures and measurement files summarized in this report were produced on 2026-12-17. The committed fixture hash and tested NOOBUG commit are recorded in `results/comparison-results.json`.
