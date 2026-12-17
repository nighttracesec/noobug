# Security policy

NOOBUG is experimental software and is not a security boundary or sandbox.
Please do not use it to collect evidence containing production secrets or
untrusted customer data.

## Reporting a vulnerability

When the public repository is created, enable GitHub private vulnerability
reporting and use that channel for reports. This local preparation does not yet
have a configured private reporting endpoint. Do not put credentials, exploit
payloads, or sensitive logs in a public issue; enable the private channel before
inviting reports.

Include the affected version or commit, operating system, reproduction steps,
impact, and a minimal sanitized example. The maintainer will acknowledge a
report and coordinate a fix and disclosure timeline.

## Scope notes

NOOBUG launches commands supplied by its user. It does not sandbox those
commands. Export digests detect accidental corruption; they do not authenticate
the producer. Process sampling is incomplete. A failure to report a condition
does not establish that the condition is absent.
