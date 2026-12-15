# Upgrade Guide

This guide describes the migration path for `go-viya` from v0.8 through v1.0.
The authoritative checklist for each phase is tracked in the roadmap issue.

## Status

| Release | Status | Tracking |
| --- | --- | --- |
| v0.9.0 | Released | #40 |
| v0.10.0 | Released | #41 |
| v1.0.0 | Stable | #42 |

Roadmap: #43.

## Versioning and module path

- The module path is `github.com/dingdayu/go-viya` for v0.x and v1.0. No `/vN`
  suffix is added until a future v2.0.0.
- Below v1.0, a minor release (`v0.9.0`, `v0.10.0`) may contain documented
  breaking changes. Patch releases do not.
- Pin the version you depend on:

  ```bash
  go get github.com/dingdayu/go-viya@v0.9.3
  ```

- If you need to stay on the old API while adopting v0.10, pin `v0.9.x` and
  migrate when your release cycle allows it.
- Releases are tagged from `main` by Release Please. There is no separate
  long-lived release branch unless a patch must ship after the next minor has
  started.

## v0.8 → v0.9

v0.9 focuses on behavior, not renames. Code that only checks `err != nil`
continues to compile.

### Typed API errors (available)

Endpoint helpers that use the shared request executor return `*viya.APIError`
for non-2xx responses. The error includes the operation, HTTP status, SAS error
code/message/details, request ID, `Retry-After`, and a truncated raw body.
All endpoint helpers use the same executor, so non-2xx responses are
consistently returned as `*APIError`.

Before:

```go
if err != nil {
    // string matching was the only option
    if strings.Contains(err.Error(), "status code: 404") {
        // not found
    }
}
```

After:

```go
var apiErr *viya.APIError
if errors.As(err, &apiErr) {
    log.Printf("operation=%s status=%d code=%s", apiErr.Operation, apiErr.StatusCode, apiErr.Code)
}

switch {
case viya.IsNotFound(err):
    // 404
case viya.IsConflict(err):
    // 409
case viya.IsRateLimited(err):
    // 429; apiErr.RetryAfter may be set
case viya.IsServerError(err):
    // 5xx
}
```

Notes:

- `errors.Is(err, viya.ErrViyaAuthFailed)` is true for HTTP 401 responses, so
  existing authentication checks keep working.
- `APIError.Error()` deliberately does not include `APIError.Body`. The body is
  available for diagnostics but may contain deployment data; do not log it by
  default.
- A response that is not a SAS error payload is described by `http.StatusText`;
  the raw payload is available in `APIError.Body` but is never written to a
  span or included in `Error()`.
- OAuth failures preserve the underlying cause. `errors.Is(err,
  ErrViyaAuthFailed)` still matches, and `errors.As` can now retrieve the
  original `*oauth2.RetrieveError`.
- The authorization-code flow no longer sends a placeholder client secret, so
  public clients can exchange a code without one.

### `GetConfiguration` failures (available)

`GetConfiguration` now returns an error for 4xx/5xx responses instead of
returning the error body as a successful string. Code that previously parsed the
returned body must check the error first.

```go
body, err := client.GetConfiguration(ctx, "sas.identities.providers.ldap.user")
if err != nil {
    return err
}
```

### Timeouts, retries, and connection cleanup (available)

API requests now have a default two-minute timeout. Adjust it with
`WithTimeout`; pass zero to disable it and rely on context deadlines.

```go
client := viya.NewClient(ctx,
    viya.WithBaseURL(u),
    viya.WithTimeout(30*time.Second),
    viya.WithRetry(3),
)
defer client.Close()
```

`WithRetry(n)` retries idempotent requests up to `n` times after the first
attempt when the response is 429, 502, 503, or 504, or when the transport error
is retryable. `Retry-After` is honored. POST requests are never retried
automatically. Retries are opt-in: without `WithRetry`, a request is attempted
once.

Long-lived services should call `Client.Close` when the client is retired so
idle connections are released.

### Pagination and waiters (available)

Collection helpers accept optional `ListOptions` without breaking existing
calls:

```go
jobs, err := client.GetBatchJobsList(ctx, viya.ListOptions{Limit: 100, Start: 0})
```

`ListAll` follows paging until the collection is exhausted:

```go
for job, err := range viya.ListAll[viya.BatchJob](ctx, client, "/batch/jobs", viya.ListOptions{Limit: 100}) {
    if err != nil {
        return err
    }
    // use job
}
```

`WaitBatchJobCompleted` and `WaitComputeJobCompleted` poll immediately, then at
the requested interval, and return the most recent state on timeout or error.

### Hypermedia safety (available)

Server-provided links are resolved against the configured origin. Cross-origin
URLs, scheme mismatches, and URLs with user info are rejected with
`ErrUnsafeLink` before an authenticated request is sent.

## v0.9 → v0.10

v0.10 is the deliberate pre-1.0 breaking release. Every change below will be
listed in the v0.10 release notes with a before/after snippet.

### Constructor

```go
// v0.9
client := viya.NewClient(ctx, viya.WithBaseURL(u))

// v0.10
client, err := viya.New(viya.WithBaseURL(u))
if err != nil {
    return err
}
```

The base URL is validated and normalized. The unused `ctx` parameter is removed.

### Public middleware type

`WithAuthMiddleware(resty.RequestMiddleware)` is replaced by a library-owned
`WithRequestMiddleware` type. Applications that only use `WithTokenProvider` need
no change.

### Renames

| v0.9 | v0.10 | Notes |
| --- | --- | --- |
| `IdentitiesUsers` | `IdentityUser` | Single user type |
| `IdentitiesUsersResp` | `IdentityUsersResponse` | Collection |
| `BatchFileResponse` | `BatchFilesResponse` | Collection |
| `GetBatchFile` | `GetBatchFiles` | Returns a collection |
| `ErrInvalidParameter` | `InvalidParameterError` | Type alias kept for one minor |
| `Metadata` | removed | Unused exported type |
| `ProviderId` | `ProviderID` | Struct field |
| `CreationTime` | `CreationTimeStamp` | Compute types |
| `ReturnCode int` | `ReturnCode *int` | Distinguishes missing from 0 |
| `sessionId` / `jobId` | `sessionID` / `jobID` | Parameter names; callers are unaffected |

### Other breaking changes

- `GetConfiguration` returns a typed collection instead of a raw string.
- `ReportDefinitionResponse` becomes a struct with `Metadata` and `Definition`.
- `If-Match` becomes a request option; responses expose `ETag`.
- Streaming downloads are added: `DownloadFileTo` and `OpenFile`.
- The CLI moved to [dingdayu/viya-cli](https://github.com/dingdayu/viya-cli).
- The `go` directive remains 1.26 because the current OpenTelemetry, OAuth2,
  and sync dependencies require it. CI tests the supported 1.26 and 1.27
  toolchains.
- The process-wide default client is deprecated.

## Historical viya-cli behavior changes

Scripts written for the earlier example module may be in use. These changes are
intentional and require migration:

- `run` text output is a bounded summary. Use `--print-log` for the previous
  full log/listing stream.
- Default `run`/`workflow` QC is `errors`: a completed Compute job with a SAS
  `ERROR` now exits non-zero. Use `--qc off` to restore diagnostic-only output,
  or `--qc warnings`/`--fail-on-warning` for a stricter gate.
- `jobs cancel` updates state with `PUT /jobExecution/jobs/{jobId}/state?value=canceled`;
  it no longer sends `DELETE`.
- `session cleanup` previews by default. Pass `--apply` to delete; active and
  unverified-owner sessions are skipped.
- With multiple visible Compute contexts and no selector, `run`/`workflow` fail
  and list candidates instead of taking the first one. Pass `--context-name` or
  `--context-id`.
- `--artifact-dir` must be new or empty and takes an exclusive lock. Reruns need
  a new directory.
- A missing or partial Compute log is recorded as missing/partial, not as an
  empty complete log, and strict QC fails it.
- Batch `--expect-file` collection is separate from execution success; a
  completed job with missing files fails the command and keeps the file set.
- `jobs execute --request-id` is the deployed Studio flow path; `jobs submit`
  remains the ad-hoc inline code path.

See the [independent CLI documentation](https://github.com/dingdayu/viya-cli)
for the target-environment verification matrix. Local mocks do not prove compatibility with a real Viya deployment.

## v0.10 → v1.0

v1.0 contains no breaking changes from v0.10. It freezes exported names,
signatures, error sentinels, and JSON field semantics. Deprecated symbols
(`NewClient`, `ErrInvalidParameter`, and the default-client helpers) remain
available through v1.x and will be removed no earlier than v2.0.0.

After v1.0, breaking changes require a new major version, and a v2 requires the
module path to become `github.com/dingdayu/go-viya/v2`. See
[compatibility.md](compatibility.md) for the full policy.

## Pinning, rollback, and retraction

- Pin an exact minor until you have applied this guide:
  `go get github.com/dingdayu/go-viya@v0.9.3`.
- To roll back, pin the previous release:
  `go get github.com/dingdayu/go-viya@v0.8.1`.
- A withdrawn release is handled with `retract` in `go.mod` plus a new patch
  release. Deleting a tag does not withdraw a version that the module proxy has
  already cached.

## Getting help

Open an issue with the release version, the operation name, and the `APIError`
status/code. Do not include tokens, tenant URLs, or response bodies that contain
customer data.
