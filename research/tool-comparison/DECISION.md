# Engineering decision

## Answers

1. **What NOOBUG does better:** in this tested workflow, it keeps a compact, structured local record after the command exits and can compare two records without retaining output text or environment values. strace and ReproZip do not provide that same low-volume, product-level run history and comparison workflow in this experiment.
2. **What strace and ReproZip do better:** strace exposes syscall-level evidence, failing paths, errno, and short-lived process activity. ReproZip identifies opened files and processes, records environment configuration, and produces a portable `.rpz` package. They are specialized capture/reconstruction tools and expose substantially more execution context.
3. **Redundancy:** command result, exit code, and duration are already available from ordinary execution and test runners. NOOBUG's increment is retaining and comparing that metadata later, not discovering the error text. Reimplementing syscall tracing or dependency packaging inside NOOBUG would duplicate mature specialized behavior.
4. **Integrate or develop:** keep NOOBUG's local evidence/history core. Consider optional, explicit adapters that reference or import summaries/artifact digests from tools such as strace/ReproZip, with privacy review and separate opt-in. Do not make either dependency mandatory and do not copy environment data automatically.
5. **Demonstrated differential value:** persistence and comparison of minimized metadata were demonstrated. A diagnostic advantage, reduced investigation time, improved root-cause accuracy, or willingness to use the product was **not** demonstrated.
6. **Continue the current design?** Continue only as a focused local history/evidence utility while testing whether users need that history across intermittent failures. Do not expand into universal capture or replay based on this study. The current data supports a narrow engineering hypothesis, not a proven standalone product advantage.

## Limits

This was a single-machine synthetic pilot, not a blind diagnostic study, user study, benchmark across platforms, or proof of successful ReproZip replay. ReproZip's config includes inherited environment values, so its raw artifacts require careful handling. strace raw traces also include host paths and syscall details. All raw evidence remains private in WSL; only summarized results and artifact hashes are included here.
