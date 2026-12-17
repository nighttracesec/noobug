# Final status

**Status: completed for the frozen minimal comparison.** This is an experimental, single-machine synthetic study, not a diagnostic-effectiveness certification or production benchmark.

## Completed and validated

- Pinned NOOBUG source commit `6d521fadecb4ff4a5bb7900db619ff4643d08619`; local Linux binary SHA-256 and fixture SHA-256 are in `results/comparison-results.json`.
- Used a persistent WSL Linux path for the final fixture and capture set; the final corpus has six scenarios and the same Python interpreter, command arguments, working directory, input files, and expected exit code for each mode.
- Verified the direct result before wrapping each scenario. Direct, NOOBUG, strace, and ReproZip trace returned the expected fixture exit code in all six cases; ReproZip pack succeeded in all six.
- Verified direct, NOOBUG, and strace stdout/stderr byte-for-byte. ReproZip preserved the fixture output; ReproZip's own notices/warnings were excluded for that comparison.
- Ran a single 30-run interleaved Hyperfine benchmark with 5 warmups for Direct, NOOBUG, strace, and ReproZip trace. Measured ReproZip pack separately (10 runs, 2 warmups).
- Ran single directional resource samples with GNU `time -v`; recorded per-case NOOBUG DB sizes, ReproZip DB/package sizes, and hashes for raw strace/ReproZip files.
- Confirmed that NOOBUG `runs`, `inspect`, and `compare` preserve and compare two completed executions; this reports differences, not causal proof.
- Kept all raw traces, configs, SQLite stores, and `.rpz` packages in WSL private storage. The checkout contains summaries and hashes only.

## Definitive result and limits

All tested commands behaved as expected. NOOBUG's demonstrated increment is small, durable, privacy-minimized execution history and comparison. strace exposes syscall/file/connection/process detail. ReproZip discovers process/file/environment context and creates large packages. In this simple corpus the errors were already visible in ordinary output, so we did **not** demonstrate that NOOBUG improves diagnosis or reduces investigation time.

The study did not test replay/unpacking of the `.rpz` packages, human/agent diagnosis, Windows, other Linux distributions, or long-running workloads. It does not establish statistical significance or product-market value. See [RESULTS.md](RESULTS.md), [CAPABILITY_MATRIX.md](CAPABILITY_MATRIX.md), [PERFORMANCE.md](PERFORMANCE.md), and [DECISION.md](DECISION.md).

The earlier 157 ms Python reference and failed missing-`/tmp` attempt are not used as results. Their files are kept separately as historical artifacts, labeled as antecedent/invalid.
