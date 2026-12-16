# Service Facade

Status: all service groups are implemented. The flat `Client` API remains the
source of truth and is still fully supported.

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
│   ├── Jobs
│   └── Files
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
| `Batch.Jobs` | `List`, `Get`, `Create`, `CreateVersioned`, `CreateWithReceipt`, `Delete`, `Cancel`, `SendInput`, `Output`, `State`, `Wait` |
| `Batch.FileSets` | `List`, `Get`, `Create`, `Delete` |
| `Batch.Files` | `List`, `Get`, `Download`, `DownloadTo`, `Open`, `Upload`, `UploadFromReader` |
| `Batch.Servers` | `List`, `Get`, `Delete` |
| `Compute.Contexts` | `List`, `Get` |
| `Compute.Sessions` | `Create`, `List`, `Get`, `Delete`, `State`, `SetState`, `Cancel` |
| `Compute.Jobs` | `Create`, `CreateWithReceipt`, `List`, `Get`, `Delete`, `State`, `SetState`, `Cancel`, `Wait`, `Log`, `LogText`, `Listing`, `ListingText` |
| `Compute.Files` | `Properties`, `Fileref`, `FileContent`, `FilerefContent`, `DownloadFileToLimited`, `DownloadFilerefToLimited` |
| `CAS.Servers` | `List` |
| `CAS.Libs` | `List`, `Get` |
| `CAS.Tables` | `List`, `Get`, `Columns`, `Rows`, `Load`, `Unload`, `Promote`, `UploadCSV`, `UploadCSVFromReader` |
| `Files` | `List`, `Get`, `Upload`, `UploadFromReader`, `Download`, `DownloadTo`, `Open` |
| `JobExecution` | `List`, `Get`, `Submit`, `SubmitWithReceipt`, `SubmitRequest`, `SubmitRequestWithReceipt`, `Cancel`, `Log`, `LogInfo`, `LogBounded` |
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
4. CAS + Reports + Models (implemented).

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

## More examples

### Compute

```go
session, err := client.Compute.Sessions.Create(ctx, contextID, viya.CreateComputeSessionRequest{
    Name: "adhoc",
})
if err != nil {
    return err
}
defer client.Compute.Sessions.Delete(ctx, session.ID)

job, err := client.Compute.Jobs.Create(ctx, session.ID, viya.CreateComputeJobRequest{
    Code: []string{"proc print data=sashelp.class; run;"},
})
if err != nil {
    return err
}

final, err := client.Compute.Jobs.Wait(ctx, session.ID, job.ID, 2*time.Second)
if err != nil {
    return err
}
log, err := client.Compute.Jobs.LogText(ctx, session.ID, job.ID)
```

### CAS

```go
servers, err := client.CAS.Servers.List(ctx, viya.ListOptions{Limit: 20})
libs, err := client.CAS.Libs.List(ctx, serverID, viya.ListOptions{Limit: 50})
tables, err := client.CAS.Tables.List(ctx, serverID, "Public", viya.ListOptions{Limit: 50})
rows, err := client.CAS.Tables.Rows(ctx, serverID, "Public", "CLASS", viya.ListOptions{Limit: 10})
```

### Files

```go
file, err := client.Files.Upload(ctx, "program.sas", "text/plain", content)
if err != nil {
    return err
}

var out bytes.Buffer
if err := client.Files.DownloadTo(ctx, file.ID, &out); err != nil {
    return err
}

reader, err := client.Files.Open(ctx, file.ID)
if err != nil {
    return err
}
defer reader.Close()
```

### Identity and Models

```go
groups, err := client.Identity.Groups.List(ctx, viya.ListOptions{Limit: 20})
group, err := client.Identity.Groups.Get(ctx, groupID)

project, err := client.Models.Projects.Get(ctx, projectID)
score, err := client.Models.Modules.Score(ctx, moduleID, stepID, viya.ScoreDataRequest{
    Inputs: []viya.ScoreInput{{Name: "age", Value: 42}},
})
```

Every facade method has a flat equivalent. For example,
`client.Compute.Jobs.Get` calls `client.GetComputeJobInfo`, and
`client.Files.Open` calls `client.OpenFile`.
