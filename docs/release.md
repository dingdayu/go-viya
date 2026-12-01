# Release Engineering

This project uses semantic versioning, release-please-compatible commit
messages, release-please configuration for version and changelog automation, and
GoReleaser for GitHub Release creation.

## Release Pipeline

`release-please.yml` opens and updates the release pull request and creates the
release tag. When a release is created, it calls `release.yml` as a reusable
workflow, which runs the tests, validates the GoReleaser configuration, and
publishes the release assets. A tag push does not start `release.yml` on its own,
so exactly one publish job runs per release; use `workflow_dispatch` on the
Release workflow to republish an existing tag.

GoReleaser keeps the release notes written by Release Please
(`release.mode: keep-existing`) instead of replacing them with its own
changelog.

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

Format user-facing changes for GitHub Releases using these categories:

- Added: new API or capability.
- Changed: behavior changes that users may notice.
- Fixed: bug fixes.
- Deprecated: API that remains available but should be avoided.
- Removed: breaking changes, only for major versions.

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

For release preparation, validate release configuration when GoReleaser is
available:

```bash
goreleaser check
```

After the first public tag exists, use Go module compatibility checks before
tagging a release:

```bash
go run golang.org/x/exp/cmd/gorelease@latest -base=latest
```

`gorelease` may fail before the first public version exists; do not treat that
as a project failure before an initial release.
