# Results: NOOBUG, strace, and ReproZip

Study scope: six synthetic Python cases, run on Ubuntu 26.04.1 in WSL2. The exact tested NOOBUG source was commit `6d521fadecb4ff4a5bb7900db619ff4643d08619`; the Linux binary was built locally from that checkout. Versions, hashes, exit codes, storage summaries, resource samples, and benchmark arrays are in [comparison-results.json](results/comparison-results.json). Reproduction scripts are [run-closed-study.sh](scripts/run-closed-study.sh), [run-paired-benchmark.sh](scripts/run-paired-benchmark.sh), [analyze-study.py](scripts/analyze-study.py), and [fixture.py](fixtures/fixture.py).

## Corpus result

| Scenario | Expected exit | Direct | NOOBUG | strace | ReproZip trace | ReproZip pack |
|---|---:|---:|---:|---:|---:|---:|
| Success | 0 | 0 | 0 | 0 | 0 | 0 |
| Missing file | 2 | 2 | 2 | 2 | 2 | 0 |
| Child process succeeds | 0 | 0 | 0 | 0 | 0 | 0 |
| Child process fails | 7 | 7 | 7 | 7 | 7 | 0 |
| Required environment variable absent | 3 | 3 | 3 | 3 | 3 | 0 |
| Connection refused at loopback `127.0.0.1:1` | 4 | 4 | 4 | 4 | 4 | 0 |

All applications produced their expected output. Direct, NOOBUG, and strace stdout/stderr were byte-identical in every case. ReproZip preserved the fixture output but added its own configuration and warning messages. Exit status and output correctness show the wrappers did not change the fixture result; they do not show that any tool diagnosed the cause better.

## What the captures show

- **Direct:** the visible error and process exit status are available during the run. No execution record or evidence remains after it unless the user saves it separately.
- **NOOBUG:** each separate SQLite database retained status, exit code, duration, executable, argument count, workspace identity, certainty, and partial process observations. One observation (`python3`) was recorded for each case. For the child case, the child slept 30 ms; NOOBUG explicitly reports that descendants shorter than 250 ms may be missed, and the child was absent from its sample. A separate two-run store showed history and `compare` reporting status, exit-code, and duration differences. That comparison correctly warns that differences do not prove causation.
- **strace 6.19:** `-ff` created per-process text traces. In the missing-file case it recorded the failing `openat` and `ENOENT`; in the loopback case it recorded the `connect` syscall; the child case generated separate process trace files. This is much deeper event evidence than NOOBUG's periodic process sample, but requires interpretation and explicit trace-file handling. The raw traces are not a persistent queryable execution history.
- **ReproZip 1.3.2:** `trace` produced a SQLite trace database and config for each case; `pack` succeeded for all six, producing 6.46 MiB packages for single-process cases and 6.47 MiB for the child cases. Its DB summary showed 432 opened-file rows and one process for single-process runs, and 541 opened-file rows and two processes for child runs. The config contains an `environ` section with inherited environment values; raw config and packages therefore remain private. This study tested capture and packaging, not successful unpacking/reproduction of each package.

Raw strace logs, ReproZip databases/packages, and stdout/stderr are not included in this public repository because they can disclose host paths and inherited environment values. The excerpts in [evidence/](evidence/) are sanitized, available to every reader, and hashed in `evidence/SHA256SUMS`; the hash list does not claim to make private raw captures publicly verifiable. No real credentials or personal files were used.

## Diagnostic value

The clearest actionable failure in the corpus is the absent-file case. The terminal output already identifies `absent.txt`; strace additionally records the failed system call and errno; ReproZip records execution/file context; NOOBUG preserves that the command failed and allows later comparison, but does not retain the error text or accessed path. For this fixture, NOOBUG adds durable history, not a newly discovered cause.

These are controlled demonstrations of capture behavior, not a blind study with independent developers or agents. We have not measured time-to-diagnosis, solution rate, or reduced investigation effort.
