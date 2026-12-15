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

## Independent SDK and CLI tags

The SDK and the CLI have separate release histories and tags:

- SDK: `vX.Y.Z` for `github.com/dingdayu/go-viya`;
- CLI: `viya-cli-vX.Y.Z` for `examples/viya-cli`.

The SDK compatibility jobs must select only SDK tags (`v[0-9]*`). They must never
compare against a `viya-cli-v*` tag. Release Please remains the SDK tag publisher;
the CLI workflow only reacts to `viya-cli-v*` and must not create or move either
tag.

## CLI Release Artifacts

`examples/viya-cli` has a separate artifact workflow
(`.github/workflows/cli-release.yml`) that builds a versioned binary archive and
SHA-256 checksum, then verifies version, commit, platform, and unpacked skill
installation outside the checkout. It uploads workflow artifacts and does not
publish a GitHub Release, Homebrew tap, or registry. Go module tags remain the
library release mechanism.

The v1 CLI artifact is `linux/amd64`; its archive is
`viya-cli_<version>_linux_amd64.tar.gz` with the matching
`.tar.gz.sha256` file. The archive contains the binary, `README.md`,
`README.zh.md`, and `LICENSE`. Verify the checksum before extraction.

`examples/viya-cli/scripts/package-cli.sh` supports:

- `MODE=workspace` — development and CI smoke test, using the local replace.
- `MODE=candidate SDK_DIR=<sdk-checkout>` — build a copied CLI module against
  an unpublished candidate SDK through a Go workspace and a temporary workspace
  replace. The copied CLI module has no local checkout replace.
- `MODE=module SDK_VERSION=<published SDK tag>` — the CLI release gate, with no
  checkout or local replace. The version must already be published.

`gorelease -base=v1.0.0` currently suggests SDK `v1.1.0`; use that as the first
CLI SDK lock.

Before creating a CLI tag:

1. Run the full candidate build and archive verification.
2. Publish the matching SDK tag (`v1.1.0`).
3. Set `SDK_VERSION` and `examples/viya-cli/go.mod` to that same published tag.
4. Create `viya-cli-vX.Y.Z` only after the SDK is available from the module
   proxy.

## When to Reintroduce GoReleaser

This repository ships a library, so a tag is the whole release and GoReleaser has
nothing to build. There is no `.goreleaser.yaml` and no release workflow by
design. GoReleaser becomes useful again when a tag can no longer deliver what
users need:

- A binary is released, for example `examples/viya-cli` or anything under `cmd/`.
  GoReleaser then owns the platform matrix, archives, and checksums.
- Artifacts move somewhere other than the GitHub Release: a Homebrew tap, a
  container image, or a package registry.
- Release notes have to come from something other than Conventional Commits.

Reintroducing it also means choosing one publisher again: either Release Please
creates the tag and calls a GoReleaser workflow, or a maintainer pushes the tag
and a tag-triggered GoReleaser publishes it. Two publishers for one tag race on
the same release and leave it half-published.
