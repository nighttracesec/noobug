# Changelog

This project follows Semantic Versioning. Releases remain experimental `0.x`
versions until the documented diagnostic and compatibility limitations are
resolved.

## v0.1.0-alpha.1 - 2026-12-17

- Add Windows Job Object containment for commands launched by NOOBUG.
- Protect the default Windows evidence directory with a dedicated ACL and secure exported files.
- Reject duplicate JSON properties, excessive JSON nesting, and oversized imports.
- Add a controlled diagnostic corpus and workload benchmarks.
- Add Linux and native Windows CI, plus a gated alpha release workflow.
- Publish Linux/amd64 and Windows/amd64 archives with SHA-256 checksums, SPDX inventories, and GitHub Actions provenance attestations.

This experimental release does not establish root-cause detection or universal replay. See the README and diagnostic results for tested scope and limitations.

## Unreleased

- Add local analysis of supplied stack traces and distributed span events.
- Add opt-in local stderr capture for later diagnosis.
- Add repository skills for investigation, regression, concurrency, tracing, reproduction and reporting.
