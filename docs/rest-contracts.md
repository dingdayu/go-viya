# REST Contracts Added After v1.1.0

This document records the protocol facts added to `go-viya` for the standalone
`viya-cli`. The v1.1.0 exported API remains the compatibility baseline; all
additions here are additive. The SDK models REST identity, media types, status,
integrity, and protocol errors only. Clinical QC, DAGs, SAS templates, NAS/SMB
mount mapping, agent workflows, and artifact directory management stay in the
caller.

Verification terms used below:

- **Documented + local contract test**: checked against the public SAS Viya REST
  documentation/OpenAPI and exercised with local `httptest` contract servers.
- **Deployment acceptance required**: the current repository has no live SAS
  Viya tenant, so the behavior still needs confirmation on the target cadence and
  lockdown configuration.

## 1. Batch job submission

Reference: `batch-v4/createJob` and the Batch v4 OpenAPI specification.

### Wire contract

SAS batch job request media types:

| Request schema | Content-Type | Fields |
| --- | --- | --- |
| Version 1 | `ContentTypeBatchJobRequestV1` (`application/vnd.sas.batch.job.request.sas.batch+json;version=1`) | `fileSetId`, `launcherOptions`, `sasProgramName`, `version` plus base options |
| Version 2 | `ContentTypeBatchJobRequestV2` (`application/vnd.sas.batch.job.request.sas.batch+json;version=2`) | Version 1 fields plus `logFile`, `listFile`, `outputDir` |
| Legacy v1 call | `application/json` | Version 1 fields; preserved for existing `CreateBatchJob` callers, including historical Version 1 requests with `logFile`/`listFile`/`outputDir` |

Strict rules enforced before any HTTP request by `CreateBatchJobVersioned`
and `CreateBatchJobWithReceipt` (and by `SubmitBatchJobRequest.Validate`):

- `version` must be `1` or `2`.
- `fileSetId`, `launcherOptions.batchContextId`, and `sasProgramName` must be
  non-empty.
- `restartType`, when set, must be `job`, `label`, `none`, or `step`.
- `logFile`, `listFile`, and `outputDir` require version 2.
- Documented length limits are checked locally.

API entry points and compatibility:

- `CreateBatchJob(ctx, req)`: legacy compatibility entry. Version 1 keeps the
  established `application/json` wire and does not apply the newer strict
  v1/v2 field-combination check, so older CLI calls using `Version: 1` with
  `LogFile`/`ListFile`/`OutputDir` still reach the service exactly as before.
  Version 2 sends `ContentTypeBatchJobRequestV2`. Never retries.
- `CreateBatchJobVersioned(ctx, req)`: strict explicit versioned path using
  `ContentTypeBatchJobRequestV1` or `ContentTypeBatchJobRequestV2`. Rejects
  invalid field/version combinations locally before sending. Never retries.
- `CreateBatchJobWithReceipt(ctx, req)`: strict explicit versioned path plus
  `BatchJobReceipt` with outcome (`succeeded`/`SubmissionAccepted`, `rejected`,
  `unknown`, `not_sent`), returned job ID, validated same-origin `Location`,
  request tracking ID, HTTP status, and the decoded job.
- `SubmitJobExecutionCodeWithReceipt(ctx, req)` and
  `SubmitJobExecutionRequestWithReceipt(ctx, jobRequestID)` apply the same
  typed-receipt and no-retry contract to Job Execution inline-code and persisted
  job-request submissions (`JobExecutionSubmitReceipt`).
- `CreateComputeJobWithReceipt(ctx, sessionID, req)` applies the same contract to
  Compute job creation (`ComputeJobReceipt`).
- Existing APIs (`CreateBatchJob`, `SubmitJobExecutionCode`,
  `SubmitJobExecutionRequest`, `CreateComputeJob`) remain available and also do
  not retry non-idempotent POST submissions.
- Local validation returns `not_sent`. Explicit 4xx responses are `rejected`,
  except HTTP 408 which is `unknown`. Transport errors/timeouts, lost responses,
  ambiguous 5xx responses, and responses without a verifiable resource ID are
  `unknown`. Submission is not guaranteed to be idempotent or "exactly once".

### Compatibility and migration

- Existing v1 callers using `CreateBatchJob(..., {Version: 1, LogFile: ...})`
  are intentionally not broken: the legacy entry continues to send
  `application/json` with the supplied fields. No migration is required for
  those callers.
- New callers and callers requesting v2 should use `CreateBatchJobVersioned`
  or `CreateBatchJobWithReceipt`. Those strict entries enforce the v1/v2 schema
  split and the versioned request media type locally before any HTTP request.
- There is no silent fallback from strict v2 rejection to v1 or another backend,
  and no automatic resubmission after an unknown outcome.

### Program source and pod path boundary

- The SAS program is transported through the file set named by `fileSetId`.
  `fileSetId` is always required. An empty `fileSetId` is never used as a
  fallback, and an absolute `sasProgramName` is not interpreted as a NAS or pod
  path.
- `logFile` and `listFile` (version 2+) specify where the service should write
  that artifact:

  | Configuration | Service-side target |
  | --- | --- |
  | Not set | No explicit remote log/list path is requested. Do not assume a
  client-readable log exists in the file set; read the job record and list the
  file set separately to discover what the deployment produced. |
  | Bare file name | If `outputDir` is set, the file goes under `outputDir` in
  the Batch server pod. Without `outputDir`, it is uploaded to the file set. |
  | Absolute path | Path inside the Batch server pod. The job needs permission
  to create/access it there; it is not automatically uploaded to the file set. |

- `outputDir` (version 2+) therefore changes the destination of bare `logFile`
  and `listFile` names. It is a directory inside the Batch server pod; the
  default remains uploading output to the file set.
- `logFile` is a server write instruction, not a client download selector.
  Fetching the job (`GetBatchJobInfo`) and downloading a file from the file set
  (`DownloadBatchFile*`) remain independent read operations.
- A single native `logFile` is not promised to write to both NAS and the file
  set. Pod/NAS mapping, SAS preambles, log collection policy, and any
  `--log-nas` style workflow belong to the caller; the SDK adds no `shared:`
  or NAS environment semantics.
- These fields do not create a contract for starting a program directly from a
  NAS mount. The SDK makes no automatic fallback between file-set output and pod
  paths, does not switch versions/backends after failure, and does not resubmit
  a job.

Deployment acceptance (not verifiable here):

- Confirm the target deployment accepts the selected versioned media type.
- Confirm whether the Batch pod can see/write the configured `logFile`,
  `listFile`, and `outputDir` paths, including UID/GID and mount permissions.
- Confirm NAS/SMB/NFS access policy separately before a caller relies on any
  direct path; do not infer support from the REST schema.

## 2. Job Execution logs

Reference: `jobExecution-v7/getJob` (`logLocation` and `links` rel `log`) and the
Files Service content endpoint `/files/files/{fileId}/content`.

### Location resolution

- Prefer `job.logLocation`; then a same-origin `links` entry with `rel=log`
  (GET only); then log entries in `results` for older deployments.
- Only a Files Service resource URI matching `/files/files/{id}` receives a
  `/content` suffix. A URI already ending in `/content` is used as-is. Any other
  provider content URI is read as provided without appending a suffix.
- `Client.Resolve` keeps same-origin/user-info checks. Log reads do not follow
  redirects, so credentials are not forwarded to an unverified location.

### Bounded read contract

`GetJobExecutionJobLogInfoBounded(ctx, jobID, maxBytes)` (and the existing
`GetJobExecutionJobLogInfo`, which uses `DefaultJobExecutionLogLimit`) returns
`JobExecutionLogInfo`:

- `Status`: `available`, `empty`, `not_generated`, `missing`,
  `permission_denied`, `authentication_failed`, `too_large`, `partial`,
  `unexpected_content`, or `unavailable`.
- `ContentType`, `ContentLength` (`-1` if unknown), `BytesRead`, `BytesLimit`,
  `ContentRange`, `ETag`, `Complete`, `ResolvedTarget`, plus `Content` only for
  a complete verified body.

Rejected instead of treated as normal log text:

- HTML login pages (`text/html`/`application/xhtml+xml` or HTML body) and SAS
  JSON error documents, matching `ErrUnexpectedContent`.
- Unsolicited `206 Partial Content` or `Content-Range` on a full read, matching
  `ErrUnexpectedPartialContent`.
- Truncated bodies, matching `ErrContentTruncated`; over-limit bodies, matching
  `ErrContentTooLarge`.
- 403/401 remain structured `*APIError` permission/authentication failures.

`GetJobExecutionJobLog` is retained for compatibility and now reads through the
bounded path; new callers should use `GetJobExecutionJobLogInfoBounded` and
check `Status`/`Complete` rather than treating placeholder text as a log.

Deployment acceptance (not verifiable here):

- Confirm which JES providers are installed and whether `logLocation` points to
  a Files Service resource or a provider-owned content URL.
- Confirm provider redirect/login-page behavior under the target lockdown.

## 3. Compute session files and filerefs (read-only)

Reference: Compute v22/v24 `getFileContentFromSystem`,
`getFileorDirectoryProperties`, `getFileref`, and `getFile`. Path parameters use
`~fs~` in place of each forward slash.

Implemented read-only methods:

- `GetComputeFileProperties(ctx, sessionID, filePath, opts...)`
  (`GET /compute/sessions/{sessionId}/files/{filePath}`, optional `expandPath`).
- `GetComputeFilerefInfo(ctx, sessionID, fileref)`
  (`GET /compute/sessions/{sessionId}/filerefs/{fileref}`).
- `GetComputeFileContentBounded(ctx, sessionID, filePath, maxBytes)`
  (`GET /compute/sessions/{sessionId}/files/{filePath}/content`).
- `GetComputeFilerefContentBounded(ctx, sessionID, fileref, maxBytes)`
  (`GET /compute/sessions/{sessionId}/filerefs/{fileref}/content`).
- Facade equivalents under `Client.Compute.Files` (`Properties`, `Fileref`,
  `FileContent`, `FilerefContent`).

`ComputeFileContent` embeds `ContentInfo` with media type, advertised length,
bytes read, `Content-Range`, `ETag`, HTTP status, and completeness. Content
reads reject unsolicited partial/range responses and truncation, never follow
redirects, and preserve the returned media type (including `text/html` when it
is genuinely the file's media type). Missing (404), forbidden (403), and
unsupported method/media type (405/406/415/501, matching `ErrUnsupported` and
`IsUnsupported`) remain distinguishable. Bounded reads handle `math.MaxInt64`
without `maxBytes+1` overflow.

For larger TFL outputs that should not be buffered in memory,
`DownloadComputeFileToLimited` and `DownloadComputeFilerefToLimited` (facade:
`Compute.Files.DownloadFileToLimited` / `DownloadFilerefToLimited`) stream into an
`io.Writer` with a local byte limit and return `ComputeFileDownload`. Any
over-limit, range/partial, truncation, cancellation, or writer failure returns an
error and leaves `Complete` false; partial writes are never reported as complete.
The existing bounded byte-slice methods remain available. All file/fileref
methods are read-only and never create a Compute session or assign a fileref.

Fileref methods only read an existing fileref. Assigning/creating a fileref is a
separate mutating operation and is intentionally not wrapped as read-only.

These methods were verified against the public Compute v22/v24 documentation and
local mock contract tests only. Deployment acceptance (not verifiable here):

- Confirm the deployed Compute version supports the files/fileref endpoints.
- Confirm session filesystem lockdown, path traversal policy, fileref access
  mode, and whether the Compute server process can access the target directory.

## 4. Collection pagination

`ListAll` now:

- follows a same-origin GET `next` link when supplied (validated with
  `Client.Resolve`), including when a page is shorter than its limit;
- uses a reported total `count` to continue short pages and stop at a verified
  final page;
- honors a server-reduced page `limit` without treating it as truncation;
- checks explicit numeric offsets against the actual consumed interval: a next
  `start` greater than `previous start + len(items)` is a gap and a smaller value
  is an overlap; both return an incomplete-listing error;
- follows opaque cursor links without inventing `start`/`limit` parameters, and
  returns an incomplete-listing error when completeness cannot be proven;
- checks empty pages before the reported count, duplicate consecutive pages,
  count/next contradictions, repeated next links, and no-progress loops;
- returns `IncompleteListError` matching `ErrListIncomplete` after any items
  already yielded when completeness cannot be confirmed (for example a short
  page with neither count nor next link);
- preserves context cancellation and stops quietly when the caller breaks early.

The CAS table-column helper now uses the same pagination path. Callers should
treat an `ErrListIncomplete` error as partial results and surface it to
operators instead of reporting a complete listing.

## New call examples

```go
// Batch v2 with explicit versioned media type and typed receipt.
receipt, err := client.CreateBatchJobWithReceipt(ctx, viya.SubmitBatchJobRequest{
    FileSetID:      fileSetID,
    SASProgramName: "program.sas",
    Version:        2,
    OutputDir:      "/pod/output",
    LogFile:        "program.log",
    ListFile:       "program.lst",
    LauncherOptions: viya.LauncherOptions{
        BatchContextID: batchContextID,
        JobName:        "clinical-run",
    },
})
if errors.Is(err, viya.ErrViyaAuthFailed) {
    return err
}
if receipt.Outcome == viya.SubmissionUnknown {
    // Do not blindly resubmit; reconcile using receipt.RequestID/Location.
}

// Job Execution log bounded read with integrity metadata.
info, err := client.GetJobExecutionJobLogInfoBounded(ctx, jobID, 2<<20)
if err != nil {
    return err
}
if info.Status == viya.JobLogAvailable && info.Complete {
    use(info.Content)
}

// Compute file properties and bounded content without a local mount.
props, err := client.GetComputeFileProperties(ctx, sessionID, "/tmp/out.log")
content, err := client.GetComputeFileContentBounded(ctx, sessionID, "/tmp/out.log", 2<<20)
if errors.Is(err, viya.ErrContentTooLarge) {
    // content.BytesRead and content.ContentType are still available.
}

// Collections now surface incomplete pagination as an error.
for job, err := range viya.ListAll[viya.BatchJob](ctx, client, "/batch/jobs", viya.ListOptions{Limit: 100}) {
    if errors.Is(err, viya.ErrListIncomplete) {
        return err // partial items were already yielded
    }
    if err != nil {
        return err
    }
    use(job)
}
```

## viya-cli integration points

- Batch submission: use `CreateBatchJobWithReceipt` for primary flows (or
  `CreateBatchJobVersioned` / legacy `CreateBatchJob` where appropriate);
  surface `SubmissionUnknown` as an actionable reconciliation state.
- JES log collection: use `GetJobExecutionJobLogInfoBounded` and branch on
  `Status`, preserving `ContentType`/`BytesRead`/`Complete` in evidence.
- Compute file collection: use `Compute.Files` or flat file/fileref methods with
  a caller-selected byte limit; never assign filerefs implicitly.
- List commands: treat `ErrListIncomplete` as partial output with a nonzero
  operator-visible warning/error.
