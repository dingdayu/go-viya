# Service Facade

Status: Batch, Compute, Identity, Files, and JobExecution are implemented. CAS,
Reports, and Models remain; the flat `Client` API is still fully supported.

## Goal

Make large service areas discoverable through IDE completion without changing
behavior:

```go
jobs, err := client.Batch.Jobs.List(ctx, viya.ListOptions{Limit: 50})
job, err := client.Batch.Jobs.Get(ctx, jobID)
```

Every facade method delegates to an existing flat method. A facade must not
duplicate request logic, error mapping, or pagination.

## Shape

One level of service grouping, then one level of resource grouping:

```text
Client
├── Batch
│   ├── Contexts
│   ├── Jobs
│   ├── FileSets
│   ├── Files
│   └── Servers
├── Compute
│   ├── Contexts
│   ├── Sessions
│   └── Jobs
├── CAS
│   ├── Servers
│   ├── Libs
│   └── Tables
├── Files
├── JobExecution
├── Reports
├── Models
│   ├── Projects
│   ├── Registered
│   └── Modules
└── Identity
    ├── Users
    ├── Groups
    └── LDAP
```

Planned method names:

| Facade | Methods |
| --- | --- |
| `Batch.Contexts` | `List`, `GetByName` |
| `Batch.Jobs` | `List`, `Get`, `Create`, `Delete`, `Cancel`, `SendInput`, `Output`, `State`, `Wait` |
| `Batch.FileSets` | `List`, `Get`, `Create`, `Delete` |
| `Batch.Files` | `List`, `Get`, `Download`, `DownloadTo`, `Open`, `Upload`, `UploadFromReader` |
| `Batch.Servers` | `List`, `Get`, `Delete` |
| `Compute.Contexts` | `List`, `Get` |
| `Compute.Sessions` | `Create`, `List`, `Get`, `Delete`, `State`, `SetState`, `Cancel` |
| `Compute.Jobs` | `Create`, `List`, `Get`, `Delete`, `State`, `SetState`, `Cancel`, `Wait`, `Log`, `LogText`, `Listing`, `ListingText` |
| `CAS.Servers` | `List` |
| `CAS.Libs` | `List`, `Get` |
| `CAS.Tables` | `List`, `Get`, `Columns`, `Rows`, `Load`, `Unload`, `Promote`, `UploadCSV`, `UploadCSVFromReader` |
| `Files` | `List`, `Get`, `Upload`, `UploadFromReader`, `Download`, `DownloadTo`, `Open` |
| `JobExecution` | `List`, `Get`, `Submit`, `Cancel`, `Log` |
| `Reports` | `List`, `Get`, `Image` |
| `Models.Projects` | `List`, `Get`, `Create`, `Run` |
| `Models.Registered` | `List` |
| `Models.Modules` | `List`, `Score` |
| `Identity.Users` | `List` |
| `Identity.Groups` | `List`, `Get` |
| `Identity.LDAP` | `RefreshCache`, `GetUser`, `PatchUser`, `UpdateObjectFilter` |

## Naming rules

- No `Get` prefix in facade methods: `GetBatchJobInfo` → `Batch.Jobs.Get`.
- `List` always returns the existing collection type.
- `Download` returns `[]byte`; `DownloadTo` streams; `Open` returns
  `io.ReadCloser`.
- `State`/`SetState` mirror the current state helpers, including
  `WithIfMatch`.
- Facade fields are initialized by `New` and are never nil for a constructed
  client.

## Compatibility

- The flat API remains the source of truth and is not deprecated.
- Facades are additive. No facade may change errors, spans, retries, or
  pagination behavior.
- A facade method is a one-line delegation; tests assert delegation through a
  local `httptest` server.

## Rollout

1. Batch (implemented in `batch_facade.go`).
2. Compute (implemented in `compute_facade.go`).
3. Identity + Files + JobExecution (implemented).
4. CAS + Reports + Models.

Each step is a separate additive pull request. If the total method count grows
past roughly 150, revisit whether subpackages are preferable to the root
package facade.

## Example

```go
client, err := viya.New(viya.WithBaseURL(baseURL), viya.WithTokenProvider(tokens))
if err != nil {
    return err
}

job, err := client.Batch.Jobs.Create(ctx, viya.SubmitBatchJobRequest{
    FileSetID:      fileSet.ID,
    SASProgramName: "program.sas",
})
if err != nil {
    return err
}

final, err := client.Batch.Jobs.Wait(ctx, job.ID, 2*time.Second)
```
