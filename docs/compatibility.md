# Compatibility Policy

This policy applies from v1.0.0 onward.

## Stability promise

Within a major version, the following are stable:

- exported type, function, method, and constant names;
- function and method signatures;
- error sentinels and `APIError` fields;
- JSON field names and their meaning;
- documented behavior of endpoint helpers.

New exported API may be added in a minor release. Existing API is not removed or
changed incompatibly in a minor or patch release.

## Breaking changes

Breaking changes require a new major version. A v2 release also requires the
module path to become `github.com/dingdayu/go-viya/v2` before tagging.

The v1.0.0 release contains no breaking changes from v0.10.0.

## Deprecations

Deprecated symbols remain available for at least one minor release and are
removed only in a new major version. Deprecated symbols in v1.x:

- `NewClient` — use `New`, which returns configuration errors.
- `ErrInvalidParameter` — use `InvalidParameterError`.
- `SetDefaultClient`, `GetDefaultClient`, `MustGetDefaultClient` — pass a
  `*Client` explicitly.

These are planned for removal no earlier than v2.0.0.

## Patch releases

A patch release contains compatible bug fixes, documentation updates, and
dependency updates. It does not add new exported API.

## Retractions

A release with a serious defect is withdrawn with `retract` in `go.mod` and a
new patch release. Deleting a tag does not withdraw a version already cached by
the module proxy.

## Compatibility checks

CI runs `gorelease` and an `apidiff -incompatible` comparison against the latest
SDK tag (`v[0-9]*`) on every pull request. CLI tags (`viya-cli-v*`) are a separate
module and are never used as the SDK compatibility base. Before a release, the
same checks must pass against the previous SDK release tag.

## Out of scope

The compatibility promise does not cover:

- generated clients for every SAS Viya endpoint;
- live SAS Viya integration tests;
- behavior of SAS Viya services themselves;
- code under `examples/` and the separately versioned `viya-cli` module.
