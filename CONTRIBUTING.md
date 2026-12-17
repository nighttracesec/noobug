# Contributing to NOOBUG

NOOBUG is an experimental, local-first execution evidence tool. Contributions
should preserve local-only operation, data minimization, and honest reporting
of what was observed versus inferred.

## Before opening a change

- Read `docs/ARCHITECTURE.md`, `docs/THREAT_MODEL.md`, and `docs/PRIVACY.md`.
- Describe the user problem and the evidence that supports the proposed change.
- Do not include real secrets, personal logs, customer data, or private execution
  bundles in issues, tests, or pull requests.
- For security issues, follow `SECURITY.md`; do not publish exploit details in a
  public issue before coordinating disclosure.

## Development checks

Go 1.26.8 or a compatible Go 1.26 patch release is required by `go.mod`.

```sh
gofmt -w cmd internal
go mod verify
go test ./...
go test -race ./...
go vet ./...
```

Windows changes must also pass `scripts/test-windows.ps1` on native Windows.
Cross-compilation is useful but does not replace native execution tests.

## Pull requests

Keep changes focused. Include tests for behavior changes and update the relevant
documentation. State which operating systems you tested and list any checks that
could not run. Do not claim replay, root-cause detection, complete process
capture, or privacy guarantees that the evidence does not demonstrate.

By submitting a contribution, you agree that it is provided under the project
license, MIT, unless the contribution clearly states otherwise and the
maintainers accept that arrangement.
