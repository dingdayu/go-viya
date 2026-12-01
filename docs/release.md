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

## Release Please Credentials

Release Please runs as a GitHub App so the release pull request it opens starts
CI on its own. Activity performed with the built-in `GITHUB_TOKEN` never starts
new workflow runs, so without the App the release pull request waits for a
maintainer to approve each run.

The workflow reads two repository settings:

| Name | Kind | Value |
| --- | --- | --- |
| `RELEASE_PLEASE_APP_CLIENT_ID` | variable | Client ID of the GitHub App |
| `RELEASE_PLEASE_APP_PRIVATE_KEY` | secret | Private key of the GitHub App |

The App needs `Contents: Read and write`, `Pull requests: Read and write`, and
`Issues: Read and write` (release pull request labels), and should be installed
on this repository only. The private key belongs in the secret and in a password
manager, nowhere else: never in the repository, a workflow, logs, or examples.

When the variable is not set, the workflow falls back to `GITHUB_TOKEN` and logs
a warning. Releases still work, but their pull requests do not start CI. The
fallback is only for setting up or rolling the App; with the variable set but the
secret missing or wrong, the workflow fails instead of falling back silently.

Rotate the key yearly and whenever a maintainer with access leaves: generate a
new key on the App page, update the secret, then delete the old key. Uninstalling
the App returns the workflow to the fallback path.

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

- Below `v1.0.0`, `feat` bumps the minor version and `fix` bumps the patch version.
- From `v1.0.0` on, a breaking change bumps the major version.
- A `v2.0.0` release requires the module path to become
  `github.com/dingdayu/go-viya/v2` first; Go rejects a major version that does not
  match the module path.
- To withdraw a release, add `retract vX.Y.Z` to `go.mod` and publish a new patch.
  Deleting a tag does not withdraw a version the module proxy already cached.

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
