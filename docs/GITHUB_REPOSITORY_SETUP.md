# GitHub repository setup

This file prepares settings for a future public repository. The repository and
its GitHub settings have not been created or changed by this local preparation.

## Repository metadata

Use the name `NOOBUG` and the short description in
[`repository-metadata.json`](repository-metadata.json). Add the listed topics
through GitHub's repository settings. They describe the implementation and
avoid claims such as universal replay or automatic root-cause analysis.

Create the issue labels from [`repository-labels.json`](repository-labels.json)
only after the remote repository exists. The bug report and feature request
forms are under `.github/ISSUE_TEMPLATE/`.

## Branch and checks

Use `main` as the default branch. After the CI workflows have run successfully,
configure a ruleset for `main` that requires pull requests and both checks:

- `Linux tests and race detector`
- `Native Windows tests`

Block force pushes and branch deletion. Do not configure a check as required
before its first successful run, since GitHub will not yet have a check result
to select.

## Security and workflow settings

- Enable private vulnerability reporting before accepting security reports.
- Keep GitHub Actions permissions read-only by default; grant release write and
  attestation permissions only in the tag-triggered publish job.
- Before enabling release tags, create a `github-release` environment with a
  required reviewer and tag rules that limit who can create `v*` tags. The
  publish job has the minimum GitHub release and attestation permissions, and
  waits on this environment when its protection rules are configured.
- Require review for workflow changes once the project has maintainers besides
  the repository owner.
- Keep Dependabot updates enabled for Go modules and GitHub Actions.
- Do not add production credentials: CI uses no application secrets.

## First release

Do not create a tag until the implementation report records passing Linux and
Windows runtime tests for the exact source revision, diagnostic results,
privacy/import checks, and a reviewed module inventory. If those gates are met,
the prepared workflow is intended for an experimental `v0.1.0-alpha.1` release.
The workflow builds only Linux/amd64 and Windows/amd64, includes licenses and an
SPDX dependency inventory, computes SHA-256 checksums, and requests GitHub
artifact attestations. No release has been published.
