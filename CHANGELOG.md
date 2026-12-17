# Changelog

This project follows Semantic Versioning. Releases remain experimental `0.x`
versions until the documented diagnostic and compatibility limitations are
resolved.

## Unreleased

- Add Windows Job Object containment for commands launched by NOOBUG.
- Protect the default Windows evidence directory with a dedicated ACL and secure exported files.
- Reject duplicate JSON properties, excessive JSON nesting, and oversized imports.
- Add a controlled diagnostic corpus and workload benchmarks.
- Add Linux and native Windows CI, plus a gated alpha release workflow.
