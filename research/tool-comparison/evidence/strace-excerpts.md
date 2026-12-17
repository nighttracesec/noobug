# Sanitized evidence excerpts

These excerpts are taken from the actual strace output generated for this study. The fixture directory has been replaced with `<FIXTURE>`; no host-specific paths are included. Full traces are not published because traces can expose local paths and runtime details.

## Missing file

```text
openat(AT_FDCWD, "<FIXTURE>/absent.txt", O_RDONLY|O_CLOEXEC) = -1 ENOENT (No such file or directory) <0.000389>
```

This syscall-level detail identifies the failed operation and errno. The fixture's normal stderr also prints a `FileNotFoundError` naming `absent.txt`; this was not hidden from the direct-execution condition.

## Refused loopback connection

```text
connect(3, {sa_family=AF_INET, sin_port=htons(1), sin_addr=inet_addr("127.0.0.1")}, 16) = -1 EINPROGRESS (Operation now in progress) <0.004582>
```

## Child processes

The child scenario produced two per-process strace output files. ReproZip's trace database reported two process rows and 541 opened-file rows for each child case; single-process cases reported one process row and 432 opened-file rows. NOOBUG stored one sampled `python3` observation and missed the 30 ms child, consistent with its documented 250 ms sampling limitation. These are counts from the normalized result, not a claim that the capture included every process event.
