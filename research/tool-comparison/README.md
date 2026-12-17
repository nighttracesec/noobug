# NOOBUG tool comparison

This is a local research study, not product documentation or a release. It compares one pinned NOOBUG build, strace, and ReproZip on six controlled Python scenarios in Ubuntu 26.04.1/WSL2.

## Final outputs

- [STATUS.md](STATUS.md): completion status and tested scope.
- [RESULTS.md](RESULTS.md): six-case run results and evidence.
- [CAPABILITY_MATRIX.md](CAPABILITY_MATRIX.md): observed and documented capabilities.
- [PERFORMANCE.md](PERFORMANCE.md): paired timing and resource measurements.
- [DECISION.md](DECISION.md): engineering recommendation and limits.
- [comparison-results.json](results/comparison-results.json): machine-readable outcomes, benchmark summary, versions, and fixture/tool hashes.
- [raw-artifact-hashes.tsv](results/raw-artifact-hashes.tsv): hashes and sizes for private trace/package artifacts; raw artifacts are not included in this checkout.

## Reproduce

From Ubuntu WSL with Go 1.26.8, Python 3.14.4, strace, ReproZip 1.3.2, and hyperfine installed:

```sh
cd /mnt/c/Users/sleyt/Documents/Codex/2026-12-03/bro-x20/noobug
go build -o /root/noobug-comparison/bin/noobug ./cmd/noobug
mkdir -p /root/noobug-comparison/fixtures
cp research/tool-comparison/fixtures/fixture.py /root/noobug-comparison/fixtures/
printf 'synthetic fixture input\n' > /root/noobug-comparison/fixtures/data.txt
printf 'synthetic permission fixture\n' > /root/noobug-comparison/fixtures/denied.txt
chmod 000 /root/noobug-comparison/fixtures/denied.txt
set -o pipefail
CAPTURE_DIR=$(bash research/tool-comparison/run-closed-study.sh | tail -n 1 | cut -d= -f2-)
bash research/tool-comparison/run-paired-benchmark.sh "$CAPTURE_DIR"
python3 research/tool-comparison/analyze-study.py "$CAPTURE_DIR"
python3 research/tool-comparison/collect-private-hashes.py "$CAPTURE_DIR"
```

The capture script refuses to overwrite an existing run directory and prints its path as `CAPTURE_DIR=...`; pass that path to the analysis and hash-index scripts. Keep that output directory private: raw syscall traces, ReproZip config databases, packages, and child output can reveal host paths and inherited environment values. The `private/` directory is gitignored.

The captures and measurement files summarized in this report were produced on 2026-12-17. The committed fixture hash and tested NOOBUG commit are recorded in `results/comparison-results.json`.
