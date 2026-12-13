# viya-cli

[![中文文档](https://img.shields.io/badge/docs-中文-blue)](README.zh.md)

`viya-cli` is a SAS Viya CLI for clinical statistical programming. It supports
three paths with one binary:

- **Statisticians** run and debug SAS programs in an explicit Viya environment
  and Compute context, then collect logs, listings, ODS files, and evidence.
- **CI and schedulers** run unattended with injected credentials, versioned
  machine-readable output, QC gates, and non-overwriting run directories.
- **Agents** (for example OpenCode with the embedded `clinical-stats` skill)
  inspect bounded summaries, query preserved IDs, and plan/verify artifacts
  without pretending a completed job is a QC pass.

The CLI reuses the root `github.com/dingdayu/go-viya` typed client, context
handling, pagination, typed errors, and same-origin hyperlink checks. It does not
replace SAS Studio as the flow editor or Viya Job Execution as the scheduler.

## Install

Use a versioned release asset and verify its checksum:

```bash
tar -xzf viya-cli_v0.10.0_linux_amd64.tar.gz
sha256sum -c viya-cli_v0.10.0_linux_amd64.tar.gz.sha256
./viya-cli --version
```

Source builds remain supported:

```bash
cd examples/viya-cli
go install .
```

Release artifacts are built by `scripts/package-cli.sh`. `MODE=module` builds
without the local `replace` and is the release gate once the matching SDK
version is published; `MODE=workspace` is the development and CI smoke-test
path. The workflow uploads artifacts and does not publish a GitHub Release.

## Authentication and environment

Humans should complete the official login in their own terminal:

```bash
sas-viya auth login --profile clinical
viya-cli auth status --profile clinical
```

For CI, inject a token or client credentials from a managed secret store.
The CLI reads the official `~/.sas` cache read-only and never refreshes, repairs,
or logs out the cache. It does not claim SSO or automatic refresh.

```bash
viya-cli auth status --check              # one read-only identity request
viya-cli auth status --sas-config-dir /managed/sas -o json
viya-cli --ca-cert /etc/pki/enterprise-ca.pem run --file program.sas
```

Endpoint and authentication are selected as one group. A profile token is never
sent to a different explicit endpoint. Ambiguous profiles, missing profiles,
corrupt cache files, and expired tokens fail with redacted, actionable errors.
Password grant depends on the deployment's SAS Logon policy. TLS verification
is always enabled.

Discover Compute contexts without creating a session:

```bash
viya-cli compute contexts -o json
```

Resolution priority is flags, workflow project config, user config, environment,
then profile. An explicit `--context-name` is not overridden by a lower-priority
ID. Ambiguous names stop and list candidates. With no selector and several
contexts, the CLI stops instead of choosing the first one.

## Choose a command

| Task | Command | Execution model |
| --- | --- | --- |
| Run one SAS program now | `run` | Synchronous Compute job in a session |
| Run Git-managed SAS steps | `workflow` | Local YAML/JSON plan, one Compute job per step |
| Submit ad hoc asynchronous code | `jobs submit` | Job Execution service |
| Run an already deployed Studio flow | `jobs execute --request-id <id>` | Persisted Job Execution request |
| Isolated launcher + file set | `batch run` | Batch context, file set, STDOUT/STDERR/files |
| Review Studio-generated code | `studio export-code` | Writes code only; never executes |
| Create a dashboard from an approved template | `reports plan` / `reports create` | Visual Analytics report operations |
| Render a dashboard | `reports preview` | PNG/PDF, optional object scope |

`run`/`workflow` use Compute sessions. `jobs` uses Job Execution. `batch` needs a
Batch context and file set and cannot share WORK or macros. `reports` writes
Visual Analytics reports, not ODS TLF files.

## Run, QC, and evidence

```bash
viya-cli run --file program.sas --artifact-dir ./artifacts/run-001 -o json
viya-cli run --file program.sas --qc strict --print-log
```

The result separates execution, QC, and evidence:

- `status`: `succeeded`, `warning`, `failed`, `canceled`, `timedOut`, `unknown`
- `qc.status`: `passed`, `failed`, `incomplete`, `not_run`
- `evidence.log.status`: `complete`, `partial`, `empty`, `missing`, `not_requested`
- `jobConditionKnown` and `syscc`: unknown SYSCC is not reported as 0
- `diagnostics`, `warnings`, `resume`, `artifactDir`, `errorCode`, `phase`

Default QC is `errors`: a Compute job that reports `completed` but whose log has
a SAS `ERROR` fails. `--qc warnings` (or the legacy `--fail-on-warning`) also
fails on warnings. `--qc strict` requires complete log evidence. `--qc off`
records diagnostics without gating.

Logs are read from the documented typed collection with pagination, with a
verified text fallback. The result distinguishes empty, missing, partial, and
complete evidence. A last-page warning is included. A missing or truncated log
never passes strict QC.

`--artifact-dir` must be new or empty. The CLI creates a unique run directory,
takes an exclusive lock, and refuses concurrent or reused output. A failed run
still preserves the program, collected evidence, result, manifest, and IDs.
`manifest.json` records schema version, run ID, actual context, session/job IDs,
relative paths, SHA-256 hashes, evidence status, QC, and errors. A missing log is
recorded as missing, not written as an empty complete log. Hashes verify content;
they are not a tamper-proof audit system or a regulatory release approval.

## Batch and expected ODS files

```bash
viya-cli batch run --file tlf.sas --context-name "SAS Batch" \
  --artifact-dir ./artifacts/tlf-001 \
  --expect-file output/ae.rtf --expect-file output/ae.pdf -o json
```

The SAS program generates RTF/PDF with ODS. The CLI collects declared files from
the Batch file set, verifies name/size/hash, and records the source job. Results
separate SAS execution (`status`) from `deliverables` (`collected`, `missing`,
`unreadable`, `incomplete`, `unsupported`). The file set is kept while a job may
still use it, after a timeout or unknown state, and until expected files are
collected. A completed job with missing output is not a deliverable success.
Do not assume a remote file automatically appears in the Viya Files Service.

## Workflow plans

```bash
viya-cli workflow validate --file workflow.yaml   # syntax and schema only
viya-cli workflow check --file workflow.yaml      # files, paths, output conflicts
viya-cli workflow run --file workflow.yaml --artifact-dir ./artifacts/wf-001 -o json
```

`workflow` is a local Git-managed Compute plan, not a Studio flow. Serial steps
share the default session; isolated parallel branches get separate sessions.
Shared sessions share WORK and macros. Output paths may not escape the plan
directory. Local paths are not automatically visible on the remote host.
Top-level `outputs` may declare expected remote files; Compute/workflow
collection is reported as `unsupported` until the target deployment's channel is
verified, so no files are claimed as collected.

## Studio flows and code review

```bash
viya-cli jobs requests --limit 20
viya-cli jobs execute --request-id <id> --artifact-dir ./artifacts/flow-001 -o json
```

`jobs execute` uses the official “submit the specified job request” operation.
It records the request ID, version/modified time, actual job ID, log evidence,
and artifacts. It never submits inline code, picks a request by name, replaces a
request, or redeploys a flow. Editing the original `.flw` requires redeployment
in Studio before this command sees the new version.

```bash
viya-cli studio export-code --source content \
  --path "/Users/me/flow.flw" --media-type application/vnd.sas.dataflow \
  --out ./review/generated.sas
```

`studio export-code` writes generated SAS to a user-specified path and does not
execute, deploy, or modify the source. Generated code is for review and
debugging; changing context, session, or external dependencies may make a rerun
non-equivalent.

## Visual Analytics dashboards

```bash
viya-cli reports plan --file dashboard.yaml -o json     # zero writes
viya-cli reports create --file dashboard.yaml -o json
viya-cli reports preview --id <report-id> --format png --out ./preview/dashboard.png
```

`plan` parses a versioned, declarative spec and prints the target folder, data
source, parameters, object plan, writes, and capability boundaries. It performs
no HTTP requests. `create` copies an approved template with
`resultNameConflict=abort` (never overwriting the template or an existing
report), applies `updateData`/`setParameterValue` to the new report, then reads
the new content back to verify the actual binding. If the binding or parameter
cannot be verified, it fails instead of reporting “verified usable”.

From-scratch mode is limited to approved summary tables and `barChart`,
`pieChart`, and `listTable` objects. Other object types are rejected as outside
the verified capability boundary. `reports preview` supports PNG/PDF and an
optional object label. Unsupported filters and failed renders fail; there is no
silent fallback to an unfiltered or whole-report export. PDF export may be
asynchronous on some deployments and is reported as pending.

A dashboard is an operational/QC product. It is separate from formal ODS TLF
files.

## Skills

The binary embeds a self-contained `clinical-stats` skill and references:

```bash
viya-cli skills list
viya-cli skills install --project   # ./.opencode/skills
viya-cli skills install --user      # ~/.config/opencode/skills
viya-cli skills install --dir ./skills
```

Installation never overwrites modified files without `--force`, and an identical
reinstall is idempotent. OpenCode discovers directory skills as
`.opencode/skills/clinical-stats/SKILL.md` and loads them with `@clinical-stats`.

## Output contract

- Text is a bounded human summary: status, QC, diagnostics, IDs, artifact
  location, and warnings. `--print-log` prints full log/listing text.
- `-o json` is the stable machine interface. `schemaVersion` is versioned; new
  fields may be added.
- `ok` is not sufficient on its own. Check `status`, `qc.status`,
  `evidence.*.status`, `deliverables`, `errorCode`, and `phase`.
- Exit codes: 0 pass, 1 general failure, 2 usage/preflight, 3 authentication,
  4 QC gate, 5 artifact/evidence.
- Raw file content (for example `files download`) is not a structured JSON
  result.

## Migration notes

- `run` text output is now a summary. Use `--print-log` for the previous full
  log/listing stream.
- Default QC now fails a completed Compute job with SAS `ERROR`. Use `--qc off`
  to restore diagnostic-only behavior.
- `jobs cancel` updates job state (`PUT .../state?value=canceled`) instead of
  deleting the job record.
- `session cleanup` previews by default; pass `--apply` to delete. Active
  sessions and unverified owners are skipped.
- With several visible Compute contexts and no selector, `run`/`workflow` now
  stop and list candidates instead of choosing the first one.
- `--artifact-dir` now requires a new or empty directory and takes a lock.

## Target-environment verification matrix

The following are implemented and unit-tested against local HTTP contracts, but
must still be verified on the target SAS Viya version, license, and permissions:

| Area | Local verification | Pending target verification |
| --- | --- | --- |
| Official `sas-viya` cache | Tolerant parser, profiles, expiry, read-only, mismatch tests | Exact path/format for the installed official CLI version |
| Compute context/session | Priority, ambiguity, pair checks, session reuse | Whether the deployment exposes a session→context link |
| Compute log/listing | Typed paging, fallback, empty/missing/partial, last-page warning | Media types and paging behavior of the target Compute version |
| Job Execution | Request submit, state update, `logLocation`, same-origin | Provider log media type and async behavior |
| Batch | Return code, timeout keep, expected file collection | File set output layout and permissions |
| Studio code export | Request/response contract, no execution | `getGeneratedCode` availability and path semantics |
| VA template create | Copy, abort conflict, binding read-back | Report operation support, parameter observability, preview/PDF async |
| Skill install | Files, idempotency, conflicts, OpenCode layout | OpenCode discovery in the user's installed version |

## Examples

Synthetic data only. No real tenant URLs, credentials, study data, or production
logs belong in this repository.

- `examples/workflow.yaml`, `examples/workflow.json`: Compute workflow plans
- `examples/dashboard.yaml`: Visual Analytics template spec
- `report.schema.json`: dashboard spec schema
- `workflow.schema.json`, `workflow-user.schema.json`: workflow schemas
- `skills/clinical-stats/`: embedded agent skill and references

See [SKILLS.md](SKILLS.md) for the agent workflow and
[llms.txt](llms.txt) for the compact agent index.
