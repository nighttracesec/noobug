# Scenarios

The fixture source is [`fixtures/fixture.py`](fixtures/fixture.py). It uses only Python's standard library. The same six scenarios and expected child exit codes were used for Direct, NOOBUG, strace, and ReproZip trace.

| Case | Input/condition | Expected exit | Purpose |
|---|---|---:|---|
| `success` | No external input | 0 | Control execution and output |
| `missing-file` | Read `absent.txt` under the fixture directory | 2 | Failed file access and visible exception |
| `children` | Spawn a child that sleeps 30 ms and prints a marker | 0 | Short-lived child visibility |
| `child-fails` | Spawn a child that exits 7 | 7 | Child exit propagation |
| `env-missing` | `NOOBUG_SYNTHETIC_REQUIRED` is absent | 3 | Required environment condition without persisting any secret |
| `loopback-refused` | Connect to `127.0.0.1:1` | 4 | Local connection failure |

The direct run is checked against the expected code before instrumented runs. [exit-codes.tsv](results/exit-codes.tsv) contains the per-case outcomes; [results.csv](results/results.csv) is the normalized long-form result table. The ReproZip pack operation is a separate packaging step and therefore has its own success code of 0; that code is not the fixture's expected exit status.

This corpus is intentionally small and synthetic. It does not represent a broad set of real project defects and cannot establish diagnostic success rates.
