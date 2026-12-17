# Performance and storage

Commands used the same Python 3.14.4 fixture, persistent working directory, successful scenario, and fixed arguments. The primary Hyperfine run included Direct, NOOBUG, strace, and ReproZip trace together; Hyperfine randomized/interleaved command order, with 30 measured repetitions and 5 warmups per mode. ReproZip pack was timed separately using the already-produced success trace, with 10 repetitions and 2 warmups. Full per-run samples are in the separate benchmark JSON files under `results/`.

| Mode | Runs | p50 | p95* | Mean ± SD | Mean user + system CPU time |
|---|---:|---:|---:|---:|---:|
| Direct | 30 | 303.1 ms | 535.5 ms | 325.6 ± 93.1 ms | 335.8 ms |
| NOOBUG capture | 30 | 403.4 ms | 640.7 ms | 423.0 ± 95.2 ms | 341.8 ms |
| strace capture | 30 | 974.4 ms | 1.430 s | 1.001 ± 0.245 s | 964.9 ms |
| ReproZip trace | 30 | 2.855 s | 4.872 s | 3.135 ± 1.129 s | 2.795 s |
| ReproZip pack (separate) | 10 | 5.179 s | 6.236 s | 5.278 ± 0.404 s | 5.272 s |

\*The p95 is the nearest-rank empirical estimate from the measured sample. Hyperfine flagged statistical outliers in the study runs. These are noisy WSL measurements of a very short Python program, not production performance claims. The paired benchmark JSON and per-mode JSON carry the original timing samples.

### Resource and storage observations

A separate single run per mode was measured with GNU `/usr/bin/time -v`; these are directional samples, not robust percentiles. Peak RSS was 16,568 KiB direct, 16,576 KiB NOOBUG, 16,304 KiB strace, and 38,352 KiB ReproZip trace. Each NOOBUG per-case database was 49,152 bytes. ReproZip trace DBs were 53,248 bytes for single-process cases and 77,824 bytes for child cases. Final `.rpz` packages were 6,758,400 or 6,778,880 bytes. The strace logs are retained privately; sanitized excerpts are available under `evidence/`.

NOOBUG's median in this microbenchmark is 100.3 ms above direct (about 33%). strace is 3.21× direct and ReproZip trace is 9.42× direct by median in this setup. These ratios include tool startup and filesystem work and should not be generalized to longer commands. ReproZip packaging is a distinct 5.18 s median step, not folded into trace time. An earlier 10-run pack sample gave a different median; the JSON and table retain the later repeat to make run-to-run variability visible. No meaningful statistical significance claim is made from these samples.
