---
name: sas-viya
description: Use this skill when you need to execute SAS code, run Compute-based workflow plans, discover or manage CAS data, use Viya files, or submit Job Execution jobs on SAS Viya through the Go viya-cli example. It replaces SAS MCP server style workflows with direct CLI calls and supports text or JSON output.
---

# viya-cli Agent Skill

Use `viya-cli` when an agent needs to execute SAS code, run project workflow
plans, discover or manage CAS data assets, exchange files, or submit
asynchronous jobs on SAS Viya. It is a Go-only CLI; do not start a Python MCP
server for this workflow.

## Setup

Install from the CLI module directory when needed:

```bash
cd examples/viya-cli
go install .
```

Configuration can come from flags, environment variables, or
`~/.sas/config.json` and `~/.sas/credentials.json`.

Workflow user config can come from `~/.viya-cli/workflow.yaml`,
`~/.viya-cli/workflow.json`, or `--user-config path`. Use it only for non-secret
`contextId`, `contextName`, `autoexec`, `preCode`, `postCode`, and variables.

Common environment variables:

```bash
VIYA_BASE_URL=https://example.viya.sas.com
VIYA_ACCESS_TOKEN=...
VIYA_COMPUTE_CONTEXT_NAME="SAS Job Execution compute context"
```

## Execute SAS Code

Run short generated code:

```bash
viya-cli run --code "proc options; run;"
```

Run a file:

```bash
viya-cli run --file ./program.sas
```

Stream generated code:

```bash
printf '%s\n' "proc contents data=sashelp.class; run;" | viya-cli run --file -
```

Default output is console-friendly text. Use `-o json` when a script or agent
needs structured output. In JSON output, check `ok` first. On success, use
`listing` for report output, `log` for the full log, and `diagnostics` for
ERROR/WARNING entries. On failure, inspect `error`, `diagnostics`, `log`,
`state`, and `jobConditionCode`.

## Run, Diagnostics, and Artifacts

`run` returns ERROR/WARNING diagnostics (and NOTE lines with `--include-notes`)
and can capture an auditable bundle:

```bash
viya-cli run --file ./program.sas -o json
viya-cli run --file ./program.sas --artifact-dir ./artifacts/run-001 -o json
viya-cli run --code "data _null_; put 'check'; run;" --include-notes -o json
viya-cli workflow run --file ./workflow.yaml --artifact-dir ./artifacts/wf-001 -o json
```

JSON result fields:

- `diagnostics`: ERROR/WARNING entries (and NOTE with `--include-notes`)
- `log`, `listing`
- `state`, `jobConditionCode`
- `artifactDir` when requested

Artifact bundle for `run`:

```text
program.sas
log.txt
listing.txt
result.json
manifest.json        # "kind": "run"
```

Workflow bundle:

```text
manifest.json        # "kind": "workflow", sessions, step index
result.json
plan.yaml            # or plan.json
steps/01-step/program.sas
steps/01-step/log.txt
steps/01-step/listing.txt
steps/01-step/result.json
```

Manifests contain SHA-256 hashes and context/session/job IDs. Use
`--fail-on-warning` for a clean-log QC gate.

Install the bundled skill where the agent framework can discover it:

```bash
viya-cli skills list
viya-cli skills install --dir ~/.config/opencode/skills
viya-cli skills install --dir .claude/skills
```

The `clinical-stats` skill adds clinical/regulatory safety rules,
SDTM/ADaM/TLF guidance, and the artifact review loop.

## Runtime semantics

- `run` executes one SAS job and returns structured log diagnostics. It is not an
  interactive breakpoint debugger and has no local syntax dry-run.
- A new Compute session is created per invocation and deleted unless
  `--keep-session`.
- `--session-id` reuses an existing session; the CLI does not delete it. Use this
  to run multiple chunks against the same WORK tables and macros.
- `workflow` uses one Compute job per step. Session behavior follows
  `sessionMode` / `--session-mode`:
  - `auto` (default): serial steps share the workflow session; each parallel
    branch gets an isolated session.
  - `shared`: all steps share one session; parallel groups run one item at a time.
  - `isolated`: every step, serial or parallel, gets its own session.
  `--max-parallel` caps concurrency for isolated groups, and a `parallel` group
  can override it with `parallel.maxParallel`. In `isolated` mode there is no
  anchor session unless a step or group asks for `shared`, so `sessionId` may be
  empty while `sessions` lists the per-step sessions.
- `run` and `workflow` accept `--artifact-dir`. `run` writes `program.sas`,
  `log.txt`, `listing.txt`, `result.json`, and `manifest.json`. `workflow` writes
  `manifest.json`, `result.json`, a copy of the plan, and `steps/NN-name/`
  bundles for each executed step.
- Reclaim kept or interrupted sessions with `viya-cli session list|get|delete|
  cleanup`. `cleanup` requires `--filter-name`, `--older-than`, or both.

## CAS Discovery

All CAS discovery commands default to table-like text. Use `-o json` for JSON
shaped like:

```json
{ "ok": true, "data": {} }
```

Failures use:

```json
{ "ok": false, "error": "..." }
```

List CAS servers:

```bash
viya-cli cas servers
```

Machine-readable form:

```bash
viya-cli cas -o json servers
```

List caslibs:

```bash
viya-cli cas caslibs --server cas-shared-default --limit 50
```

List tables:

```bash
viya-cli cas tables --server cas-shared-default --caslib Public --limit 50
```

Get table metadata:

```bash
viya-cli cas table-info --server cas-shared-default --caslib Public --table HMEQ
```

Get columns:

```bash
viya-cli cas columns --server cas-shared-default --caslib Public --table HMEQ --limit 200
```

Fetch sample rows:

```bash
viya-cli cas rows --server cas-shared-default --caslib Public --table HMEQ --start 0 --limit 100
```

Prefer discovery commands before generating SAS that references unknown caslibs,
tables, or columns.

## CAS Data Operations

Upload CSV data into CAS:

```bash
viya-cli data upload-csv --server cas-shared-default --caslib Public --table WORK_UPLOAD --file ./data.csv
```

Stream CSV data:

```bash
cat ./data.csv | viya-cli data upload-csv --server cas-shared-default --caslib Public --table WORK_UPLOAD --file -
```

Promote a table to global scope:

```bash
viya-cli data promote --server cas-shared-default --caslib Public --table WORK_UPLOAD
```

## Files Service

List files:

```bash
viya-cli files list --limit 50
viya-cli files list --filter-name report
```

Upload and download files:

```bash
viya-cli files upload --name report.txt --file ./report.txt --content-type text/plain
viya-cli files download --id file-id
```

Use `-o json` for file metadata. File downloads write raw content in text mode.

## Job Execution

Submit SAS code asynchronously:

```bash
viya-cli jobs submit --code "proc options; run;" --name options-check
viya-cli jobs submit --file ./program.sas --context-name "SAS Job Execution compute context"
```

Inspect and manage jobs:

```bash
viya-cli jobs list --limit 20
viya-cli jobs status --id job-id
viya-cli jobs log --id job-id
viya-cli jobs cancel --id job-id
```

Prefer `viya-cli run` for immediate Compute execution with listing/log output.
Use `viya-cli jobs submit` when the user asks for asynchronous Job Execution
service behavior.

## Batch Service

Use `viya-cli batch` for the SAS Viya Batch service, where a SAS program runs as
an isolated launcher process instead of inside a Compute session.

Convenience path:

```bash
viya-cli batch run --file ./program.sas --context-name "SAS Batch" -o json
viya-cli batch run --code "proc options; run;" --context-id batch-context-id --keep-file-set -o json
```

Inspect and manage jobs:

```bash
viya-cli batch jobs --limit 20
viya-cli batch status --id batch-job-id
viya-cli batch output --id batch-job-id
viya-cli batch cancel --id batch-job-id
viya-cli batch delete --id batch-job-id
```

Primitives for programs with companion files:

```bash
viya-cli batch contexts
viya-cli batch file-set create --context-id batch-context-id
viya-cli batch file upload --file-set fs-id --name program.sas --file ./program.sas
viya-cli batch file upload --file-set fs-id --name input.csv --file ./input.csv
viya-cli batch submit --file-set fs-id --program program.sas --wait --include-output
viya-cli batch files --file-set fs-id
viya-cli batch file download --file-set fs-id --name program.log --out ./program.log
viya-cli batch file-set delete --id fs-id
```

`batch run` creates a file set, uploads the program, submits a job, waits, and
collects STDOUT/STDERR. It keeps the job record, deletes the file set unless
`--keep-file-set` is set, and keeps the file set when `--wait=false`.

Batch vs. Job Execution: `jobs submit` accepts inline code and is managed by the
Job Execution service. `batch` needs a batch context, file set, and uploaded
program, and it cannot share WORK tables or macros between jobs. Do not present
them as interchangeable.

## Choosing an execution command

- `run`: one synchronous Compute job with diagnostics and an optional
  artifact/QC bundle; transient session. Default for ad hoc code.
- `workflow`: local YAML/JSON plan, one Compute job per step, controllable serial
  and parallel groups and session strategy.
- `jobs`: Job Execution service; inline code, asynchronous service-managed job,
  no Compute session.
- `batch`: Batch service; batch context + file set + uploaded program, isolated
  process, STDOUT/STDERR and files instead of a Compute session.

`viya-cli workflow` is a local plan, not a SAS Studio/Viya-native flow or step
object. Do not claim to create or modify Viya flow artifacts unless a dedicated
API command exists.

## Workflow Plans

Use `viya-cli workflow` when the user has multiple SAS files that should run as
one Compute-based task. The default `auto` mode shares one Compute session for
serial steps and gives each parallel branch its own session, reducing code-domain
conflicts while avoiding cold starts for serial work. Use `shared` to force a
single session, or `isolated` for strict per-step isolation.

Validate a workflow before running it:

```bash
viya-cli workflow validate --file workflow.yaml -o json
```

Run a workflow:

```bash
viya-cli workflow run --file workflow.yaml -o json
```

Workflow grammar:

- Top-level `steps` array is serial.
- A nested array inside `steps` is a parallel group.
- A `parallel` object controls per-group concurrency and sessions:
  `parallel.steps`, `parallel.maxParallel`, `parallel.sessionMode`.
- A work item can define `name`, `file`/`work`/`path`, `code`, `log`, `listing`,
  and `variables`.
- Relative SAS and artifact paths resolve from the workflow file directory.
- `workflow.schema.json` and `workflow-user.schema.json` document the editable formats.
- `contextId` and `contextName` can be set in either project workflow config or user workflow config. Project workflow values override user defaults.
- `sessionMode` can be `auto`, `shared`, or `isolated`; set it on the workflow, in
  `defaults`, on a serial step, or on a `parallel` group.

Example:

```yaml
version: 1
name: quality-check
sessionMode: auto
defaults:
  contextName: SAS Job Execution compute context
  includeOutput: true
steps:
  - name: prepare
    file: sas/prepare.sas
  - parallel:
      maxParallel: 4
      sessionMode: isolated
      steps:
        - name: profile-customers
          work: sas/profile_customers.sas
        - name: profile-orders
          work: sas/profile_orders.sas
  - name: publish
    file: sas/publish.sas
```

Workflow runs expose path variables to SAS as macro variables and Compute job
variables, including `WORKFLOW_FILE`, `WORKFLOW_DIR`, `WORKFLOW_STEP_NAME`,
`WORKFLOW_STEP_FILE`, and `WORKFLOW_STEP_PATH`. File-backed work items also
receive `_SASPROGRAMFILE` and `_SASPROGRAMDIR`, matching the SAS VS Code
extension's path variables for relative file logic.

## Prompt Workflows

Use these workflows directly in the conversation. Generate SAS code or analysis
text first, then use `viya-cli run` only when execution is needed.

- **Debug a SAS log**: identify errors, warnings, and notable notes; for each issue, explain the likely root cause and suggest a concrete fix. If the user names a severity, focus on that level.
- **Explore a dataset**: generate production-ready profiling code for `library.dataset` using `PROC CONTENTS`, `PROC MEANS` for numeric variables, `PROC FREQ` for categorical variables, and `PROC UNIVARIATE` for distributions. Honor any focus variables.
- **Check data quality**: generate SAS code that checks completeness, duplicate keys, validity or range rules, and consistency. Include user-provided key variables and business rules, and produce a summary report with quality scores.
- **Build statistical analysis**: generate a complete analysis workflow for the requested analysis type, dataset, response variable, and predictors. Include data preparation, model fitting, diagnostics, assumption checks, and interpretation comments.
- **Optimize SAS code**: review code for the requested focus, defaulting to performance and readability. Explain what the current code does, the issue, an optimized replacement, and expected improvement.
- **Explain SAS code**: provide a block-by-block explanation tailored to the requested audience level, defaulting to intermediate. Cover what each block does, key SAS concepts, and potential issues or improvements.
- **Build a SAS macro**: create a production-quality `%macro` with parameter validation, helpful errors, a header comment with usage examples, `%LOCAL` internal variables, and SAS macro best practices.
- **Generate a report**: produce ODS and `PROC REPORT` or `PROC TABULATE` code for the requested dataset, report type, and output format, defaulting to a summary HTML report. Include titles, footnotes, formatting, summary statistics, and proper ODS open/close statements.

Keep generated SAS short and deterministic. Use explicit libraries, table names,
titles, and ODS destinations when producing report code. Do not embed secrets or
credentials in generated SAS.

## Safety

- Never include credentials in generated SAS code or logs.
- Never print credentials, tokens, passwords, or customer data unless the user explicitly provided that exact public-safe output.
- Never put credentials, tokens, passwords, tenant URLs, or customer data in workflow files or workflow user config.
- Use `-timeout` for long-running tasks.
- Use `-context-name` or `-context-id` when the deployment has multiple Compute contexts.
- Use `-o json` before parsing command output in scripts, except when intentionally downloading raw file content or raw job logs.

Remaining sas-mcp-server replacement work is tracked in `todo.md`. Do not
depend on Python runtime code for the Go-only skill.
