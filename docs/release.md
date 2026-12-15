# Release Engineering

This project uses semantic versioning and release-please-compatible commit
messages. Release Please maintains the version, the changelog, and the GitHub
Release. A Go module is published by its tag, so no build or upload step is
needed.

## Release Pipeline

`release-please.yml` opens and updates the release pull request and creates the
release tag. Merging that pull request is the release: Release Please writes the
tag, the GitHub Release, and `CHANGELOG.md`. Nothing is built or uploaded.

A Go module is published by its tag. `proxy.golang.org` indexes the tag on the
first request, and downstream users pick it up with `go get`:

```bash
go get github.com/dingdayu/go-viya@v0.9.0
```

If Release Please cannot run, publish a tag by hand on the release commit and
copy the matching `CHANGELOG.md` section into the release notes. Say in the notes
that the release was made by hand.

## Release Pull Request Checks

Release Please runs with the built-in `GITHUB_TOKEN`. GitHub does not start
workflow runs for events that token creates, so the release pull request shows its
checks as waiting: a maintainer approves the run once with **Approve and run**,
and the CI jobs then complete normally. That is the only manual step in a release.

A personal access token or a GitHub App token would remove that step by making the
pull request look like a human's. Both add a long-lived credential to store and
rotate, and the release pull request only changes `CHANGELOG.md` and
`.release-please-manifest.json`, so the run is a formality rather than a gate.
Revisit this if releases become frequent enough that the approval is a nuisance,
or if required checks make an unapproved run block a release.

## Release Notes

Release Please derives the release notes from the commit titles on `main` and
writes the same content to `CHANGELOG.md`, so the file and the GitHub Release
never disagree. Both are edited only through the release pull request.

Sections come from `changelog-sections` in `release-please-config.json`: features,
bug fixes, performance improvements, reverts, refactoring, and maintenance.
`docs:` and `test:` commits are left out. Dependency updates appear under
maintenance; drop the `chore` section from the configuration to hide them.

Pull requests are squash-merged, so the pull request title is the commit title
Release Please reads. A vague title becomes a vague entry in the notes.

## Commit Message Rules

Use Conventional Commits when committing is explicitly requested. Commits must be
atomic: one coherent behavior, documentation, test, or tooling change per
commit. If a change cannot be described by one concise subject, split it before
committing.

```text
<type>(<scope>): <subject>

[optional body]

[optional footer(s)]
```

Supported types:

- `feat:` - new feature; minor version bump.
- `fix:` - bug fix; patch version bump.
- `refactor:` - code refactoring without behavior change; patch version.
- `docs:` - documentation only; patch version.
- `test:` - test changes only; no version bump.
- `chore:` - tooling or maintenance; no version bump.

Breaking changes use `!` after the type or a `BREAKING CHANGE:` footer.

Subject guidance:

- Keep the subject to one short sentence, preferably under 72 characters.
- Describe the user-visible or maintenance outcome, not an implementation list.
- Use the imperative mood when natural: `fix token refresh race`, not
  `fixed token refresh race`.
- Do not enumerate files, tests, or internal steps in the subject.
- Avoid multi-line bodies unless the commit needs rationale, migration notes, or
  a breaking-change footer.
- Match the release-please type to the release impact: `feat` for new capability,
  `fix` for bug fixes, `docs` for documentation-only changes, and `chore` for
  maintenance that should not affect users.

Examples:

```text
fix: add missing input validation for URLs and IDs
feat: add CAS table upload support
docs: split agent guidance into focused docs
feat!: rename PatchIdentitiesLDAPGroup to PatchIdentitiesLDAPUser

BREAKING CHANGE: Rename PatchIdentitiesLDAPGroup to PatchIdentitiesLDAPUser
```

Avoid messages like these:

```text
fix: update client.go, token.go, tests, docs, and README
docs: add lots of documentation and improve things
chore: miscellaneous cleanup
```

## Release Validation

A release is tagged from a commit that already passed CI, so no build step
validates it. Before merging a release pull request, check the version, the
changelog wording, and that the diff touches only `CHANGELOG.md` and
`.release-please-manifest.json`.

After the first public tag exists, use Go module compatibility checks before
tagging a release:

```bash
go run golang.org/x/exp/cmd/gorelease@latest -base=latest
```

`gorelease` may fail before the first public version exists; do not treat that
as a project failure before an initial release.

## Version Policy

User-facing migration notes for each release live in
[`docs/upgrade.md`](upgrade.md). Update that guide in the same pull request as a
breaking or behavior-changing API change. The v1.x stability promise and
deprecation window are in [`docs/compatibility.md`](compatibility.md).

- Below `v1.0.0`, `feat` bumps the minor version and `fix` bumps the patch version.
- From `v1.0.0` on, a breaking change bumps the major version.
- A `v2.0.0` release requires the module path to become
  `github.com/dingdayu/go-viya/v2` first; Go rejects a major version that does not
  match the module path.
- To withdraw a release, add `retract vX.Y.Z` to `go.mod` and publish a new patch.
  Deleting a tag does not withdraw a version the module proxy already cached.

## SDK v1.1.0 candidate

Use `v1.0.0` as the compatibility base and `v1.1.0` as the proposed version:

```bash
go run golang.org/x/exp/cmd/gorelease@latest -base=v1.0.0 -version=v1.1.0
```

Also run the CI `apidiff -incompatible` check against `v1.0.0`. The independent
[viya-cli](https://github.com/dingdayu/viya-cli) requires this release. Its SDK
contract includes:

- Batch file-set and job helpers, known `returnCode` semantics, and
  `DownloadBatchFileToLimited`, which rejects unsolicited partial responses.
- Compute session and job helpers, known `jobConditionCode` semantics, text
  fallback with media type, and `GetComputeJobLogPageWithMetadata` /
  `GetComputeJobListingPageWithMetadata` for omitted, null, and numeric counts.
- `GetCurrentIdentityUser`, `GetFolder`, `GetGeneratedCode`, Job Execution
  request and output helpers, and Visual Analytics
  template operations, structured report readback, and PNG/PDF export.
- A caller-supplied HTTP client for the CLI's enterprise CA configuration in
  both API requests and token exchanges.

Review [release PR #68](https://github.com/dingdayu/go-viya/pull/68) after
Release Please updates it from the complete candidate on `main`. Its existing
version bump is `1.1.0`; require the refreshed notes to cover the SDK additions,
the two evidence regressions, and the CLI migration. Historical commits scoped
to the former CLI directory are excluded by the manifest configuration. For
mixed commits, keep the SDK changes and move CLI-only highlights to the
independent CLI changelog. If the generated notes still include retired CLI
build or workflow entries, curate the new version section in both the release
PR body and its `CHANGELOG.md` diff together before merging. Leave the manifest
at the currently published version until the release PR is merged. After release,
resolve `github.com/dingdayu/go-viya@v1.1.0` via a clean public module download
before using it for the CLI release build.

The SDK Release Please workflow owns the SDK tag and GitHub Release. The CLI
owns its own `vX.Y.Z` tags and binary releases in its separate repository.
