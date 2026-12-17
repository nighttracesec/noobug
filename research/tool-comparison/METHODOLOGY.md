# Methodology

## Scope and pinned inputs

This pilot compares direct execution, NOOBUG, strace, and ReproZip using six deterministic synthetic Python cases. The tested NOOBUG source is commit `6d521fadecb4ff4a5bb7900db619ff4643d08619`. Runs were performed on Ubuntu 26.04.1 under WSL2, x86_64, Linux kernel `6.18.58.1-microsoft-standard-WSL2`, AMD Ryzen 3 7320U.

Tool versions and package provenance are recorded in [comparison-results.json](results/comparison-results.json). The fixture, fixed input, and locally built NOOBUG binary are identified there by SHA-256. Each case was first run directly and checked against its expected exit status; only then was it run sequentially under each capture tool. Every run used the same persistent Linux fixture directory, Python 3.14.4 interpreter, argument vector, input files, and environment inherited from the WSL shell. No captures ran simultaneously.

## Capture procedure

- **Direct:** `python3 fixture.py CASE --root FIXTURE_DIR`; stdout, stderr, and exit code retained for comparison.
- **NOOBUG:** same child argv through `noobug capture --db CASE.sqlite -- ...`; the per-case database was then inspected. A separate store exercised `runs`, `inspect`, and `compare` on two of the same case types.
- **strace:** same child argv through `strace -ff -tt -T -s 160`; one trace output per process, plus stdout/stderr.
- **ReproZip:** same child argv through `reprozip trace`, followed by `reprozip pack` using that case's trace directory. Trace time and pack time were measured separately.

ReproZip's own notice and warning lines were excluded when comparing the fixture's output. Direct, NOOBUG, and strace output streams were compared byte-for-byte. ReproZip output was compared after removing the tool's own notices. Raw syscall traces, ReproZip configuration, SQLite databases, and `.rpz` packages stay in local private WSL storage; this public study provides sanitized excerpts and normalized counts instead.

## Performance procedure

Hyperfine ran Direct, NOOBUG, strace, and ReproZip trace together, interleaving command order, with 5 warmups and 30 measured repetitions per mode. The workload was the successful short Python fixture. ReproZip packaging was run separately against the already-created success trace with 2 warmups and 10 measured repetitions. The published values are medians of the Hyperfine samples. GNU `/usr/bin/time -v` supplied one directional CPU/RSS sample per mode; those single samples are not percentiles.

These measurements include tool startup and local filesystem work. Hyperfine reported outliers, and a short interpreter-startup-heavy fixture magnifies fixed overhead. The study does not claim statistical significance or production performance.

## Privacy and reproducibility

Fixtures use synthetic content, a missing synthetic path, and a loopback connection refusal. They do not use credentials, production endpoints, personal files, or real application data. ReproZip stores inherited environment values in its configuration, so its raw configuration and packages are deliberately not published. Sanitized syscall excerpts are in [evidence/](evidence/) and hashed in [evidence/SHA256SUMS](evidence/SHA256SUMS).

Follow [the reproduction instructions](README.md) to regenerate captures and results. The run scripts create a new persistent capture directory and refuse to overwrite an existing one.
