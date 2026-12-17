# GitHub repository setup

This file records the settings for the public `nighttracesec/noobug` repository.
Its metadata, labels, security controls, and branch/release protections are
configured as described below.

## Repository metadata

The repository name is `NOOBUG`; its description and topics are listed in
[`repository-metadata.json`](repository-metadata.json). They describe the
implementation and avoid claims such as universal replay or automatic
root-cause analysis.

Issue labels are listed in [`repository-labels.json`](repository-labels.json).
The bug report and feature request forms are under `.github/ISSUE_TEMPLATE/`.

## Branch and checks

`main` is the default branch and requires pull requests, both successful checks,
up-to-date status, and resolved review conversations:

- `Linux tests and race detector`
- `Native Windows tests`

Force pushes and branch deletion are disabled. No approval is required, so the
single repository owner can merge a pull request after its checks pass.

## Security and workflow settings

- Private vulnerability reporting, secret scanning, and push protection are enabled.
- GitHub Actions default permissions are read-only. Only the tag-triggered
  publish job receives release-write and attestation permissions.
- The `github-release` environment requires approval by `nighttracesec` and
  permits only `v*` tags. Administrator bypass is disabled; version tags
  cannot be updated or deleted.
- Dependabot alerts and updates are enabled.
- Require review for workflow changes once the project has maintainers besides
  the repository owner.
- Do not add production credentials: CI uses no application secrets.

## First release

The experimental `v0.1.0-alpha.1` tag is the first prerelease candidate. Its
workflow repeats Linux and Windows runtime tests on the tagged source, then
builds Linux/amd64 and Windows/amd64 archives only if both jobs pass and the
required environment approval is granted. It includes licenses and an SPDX
dependency inventory, computes SHA-256 checksums, and requests GitHub artifact
attestations. Windows binaries are not Authenticode-signed.
