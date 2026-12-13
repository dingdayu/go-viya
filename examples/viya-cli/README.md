# viya-cli

[![中文文档](https://img.shields.io/badge/docs-中文-blue)](README.zh.md)

`viya-cli` is a small CLI example for agent frameworks that need to execute SAS
code on SAS Viya, discover and manage CAS data assets, use Viya files, submit
asynchronous Job Execution or Batch jobs, and orchestrate Compute-based
workflow plans.

It reads configuration from flags, environment variables, and local SAS CLI-style
files:

- `~/.sas/config.json`
- `~/.sas/credentials.json`
- `~/.viya-cli/workflow.yaml` or `~/.viya-cli/workflow.json` for user-level workflow defaults

The parser accepts both simple top-level keys and common profile containers such
as `profiles`, `contexts`, and `credentials`.

Project workflow files are separate from user workflow config:

- Project workflow files describe one run, its DAG shape, Compute context defaults, file paths, and output artifacts.
- User workflow config provides user-level Compute context defaults, `autoexec`, `preCode`, `postCode`, and non-secret variables.
- Project workflow `contextId`/`contextName` overrides user workflow context defaults for that run.

## Install

From the repository root:

```bash
cd examples/viya-cli
go install .
```

Or, from the same directory, run without installing:

```bash
go run . run --code "data _null_; put 'hello from viya-cli'; run;"
```

## Configuration

Environment variables override `~/.sas` files:

```bash
export VIYA_BASE_URL="https://example.viya.sas.com"
export VIYA_CLIENT_ID="go-viya"
export VIYA_USERNAME="my-user"
export VIYA_PASSWORD="my-password"
export VIYA_COMPUTE_CONTEXT_NAME="SAS Job Execution compute context"
```

Supported authentication inputs:

- `VIYA_ACCESS_TOKEN` / `SAS_ACCESS_TOKEN`
- `VIYA_CLIENT_ID` and `VIYA_CLIENT_SECRET`
- `VIYA_USERNAME` and `VIYA_PASSWORD`, optionally with `VIYA_CLIENT_ID` and `VIYA_CLIENT_SECRET`

Supported configuration inputs:

- `VIYA_BASE_URL`, `SAS_VIYA_URL`, `SAS_SERVICES_ENDPOINT`, or `SAS_BASE_URL`
- `VIYA_COMPUTE_CONTEXT_ID` or `VIYA_COMPUTE_CONTEXT_NAME`
- `VIYA_PROFILE` or `SAS_PROFILE`

The equivalent values can also be passed with flags such as `-base-url`,
`-context-id`, `-context-name`, `-username`, `-password`, and `-access-token`.

Workflow command flags accept the same connection settings plus `--max-parallel`,
`--keep-session`, `--include-output`, and `--user-config`.

## Usage

Execute inline SAS code:

```bash
viya-cli run --code "data _null_; put 'hello'; run;"
```

Execute a local SAS program:

```bash
viya-cli run --file ./program.sas
```

Read SAS code from stdin:

```bash
cat ./program.sas | viya-cli run --file -
```

Keep the Compute session after execution:

```bash
viya-cli run --file ./program.sas --keep-session
```

The command exits non-zero on failure. By default it writes console-friendly
text. Use `-o json` when an agent or script needs the full machine-readable
result, including Compute context, session, job, final state, condition code,
diagnostics, log text, and listing text.

Capture diagnostics and auditable artifacts with `run`:

```bash
viya-cli run --file ./program.sas -o json
viya-cli run --file ./program.sas --artifact-dir ./artifacts/run-001 -o json
viya-cli run --code "proc print data=sashelp.class(obs=5); run;" --include-notes
viya-cli run --file ./program.sas --fail-on-warning -o json
```

`run` returns ERROR/WARNING diagnostics (and NOTE lines with `--include-notes`)
plus the log/listing. With `--artifact-dir` it writes `program.sas`, `log.txt`,
`listing.txt`, `result.json`, and `manifest.json` (`"kind": "run"`). The manifest
records SHA-256 hashes, context/session/job IDs, state, condition code, and
diagnostic count for traceability. `--fail-on-warning` makes warning-only logs
fail the command. A failed run still leaves a traceable program and log behind.

Workflows can also capture a bundle:

```bash
viya-cli workflow run --file ./examples/workflow.yaml --artifact-dir ./artifacts/wf-001 -o json
```

The workflow bundle contains `manifest.json`, `result.json`, a copy of the plan
(`plan.yaml` or `plan.json`), and `steps/NN-name/{program,log,listing,result}`
for every executed step. The manifest records plan and step SHA-256 hashes,
sessions, job IDs, states, and condition codes.

Install or inspect the bundled agent skill:

```bash
viya-cli skills list
viya-cli skills install --dir ./skills
viya-cli skills install --dir ~/.config/opencode/skills
viya-cli skills install --dir .claude/skills
```

The `clinical-stats` skill documents the run/artifact workflow, safety rules,
and common SDTM/ADaM/TLF tasks for AI agents.


### Runtime and session semantics

- `run` executes SAS and returns ERROR/WARNING diagnostics (optional NOTE
  lines); it is not an interactive breakpoint debugger and there is no local SAS
  syntax dry-run.
- Each `run` invocation creates a new Compute session by default and deletes it
  afterward unless `--keep-session` is set.
- `--session-id <id>` reuses an existing Compute session instead of creating
  one; the CLI never deletes a caller-provided session. Use it to run multiple
  code chunks against the same WORK tables and global macro variables.
- `workflow` creates one Compute job per step. By default, serial steps share
  one session while each parallel branch gets an isolated session. Session
  behavior is controlled by `sessionMode` (workflow or group) and
  `--session-mode`:

  | Mode | Serial steps | Parallel groups |
  | --- | --- | --- |
  | `auto` (default) | share the workflow session | one isolated session per branch |
  | `shared` | share the workflow session | reuse the workflow session and run one item at a time |
  | `isolated` | one fresh session per step | one isolated session per branch |

  `--max-parallel` sets the concurrency cap for isolated groups. A parallel
  group can override it with `parallel.maxParallel`. `sessionMode: shared`
  requires `maxParallel: 1`; the CLI also serializes a shared group and emits a
  warning if a larger cap was requested.
- In `isolated` mode no workflow anchor session is created unless a step or
  group explicitly asks for `shared`; `sessionId` may therefore be empty and the
  per-step sessions are listed in `sessions`.
- Every created session is recorded in the workflow result under `sessions`,
  including its role and whether it was deleted or kept. `--keep-session` keeps
  every session created by the run.
- Kept or interrupted sessions are reclaimed explicitly:

  ```bash
  viya-cli session list --filter-name viya-cli-
  viya-cli session get --id <session-id>
  viya-cli session delete --id <session-id>
  viya-cli session cleanup --filter-name viya-cli- --older-than 2h --dry-run
  viya-cli session cleanup --filter-name viya-cli- --older-than 2h
  ```

  `session cleanup` requires `--filter-name`, `--older-than`, or both so it
  cannot accidentally delete every visible session.

Discover CAS servers, caslibs, tables, columns, and sample rows:

```bash
viya-cli cas servers
viya-cli cas caslibs --server cas-shared-default
viya-cli cas tables --server cas-shared-default --caslib Public
viya-cli cas table-info --server cas-shared-default --caslib Public --table HMEQ
viya-cli cas columns --server cas-shared-default --caslib Public --table HMEQ
viya-cli cas rows --server cas-shared-default --caslib Public --table HMEQ --limit 25
```

CAS discovery commands default to table-like text. Use `-o json` to write
`{ "ok": true, "data": ... }` on success and `{ "ok": false, "error": "..." }`
on failure.

Upload and promote CAS data:

```bash
viya-cli data upload-csv --server cas-shared-default --caslib Public --table HMEQ_UPLOAD --file ./hmeq.csv
cat ./hmeq.csv | viya-cli data upload-csv --server cas-shared-default --caslib Public --table HMEQ_UPLOAD --file -
viya-cli data promote --server cas-shared-default --caslib Public --table HMEQ_UPLOAD
```

Use the Viya Files Service:

```bash
viya-cli files list --limit 50
viya-cli files list --filter-name report
viya-cli files upload --name report.txt --file ./report.txt --content-type text/plain
viya-cli files download --id file-id
```

Submit and inspect Job Execution service jobs:

```bash
viya-cli jobs submit --code "proc options; run;" --name options-check
viya-cli jobs submit --file ./program.sas --context-name "SAS Job Execution compute context"
viya-cli jobs list --limit 20
viya-cli jobs status --id job-id
viya-cli jobs log --id job-id
viya-cli jobs cancel --id job-id

viya-cli reports list --limit 20
viya-cli reports get --id report-id
```

Run and inspect SAS Viya Batch service jobs:

```bash
viya-cli batch contexts
viya-cli batch contexts --name "SAS Batch"
viya-cli batch run --file ./program.sas --context-name "SAS Batch"
viya-cli batch run --code "proc options; run;" --context-name "SAS Batch" --keep-file-set -o json
viya-cli batch jobs --limit 20
viya-cli batch status --id batch-job-id
viya-cli batch output --id batch-job-id
viya-cli batch cancel --id batch-job-id
viya-cli batch delete --id batch-job-id
```

Lower-level Batch primitives:

```bash
viya-cli batch file-set create --context-id batch-context-id
viya-cli batch file upload --file-set fs-id --name program.sas --file ./program.sas
viya-cli batch files --file-set fs-id
viya-cli batch submit --file-set fs-id --program program.sas --wait --include-output
viya-cli batch file download --file-set fs-id --name program.log --out ./program.log
viya-cli batch file-set delete --id fs-id
```

`batch run` is the convenience path: it creates a file set, uploads the
program, submits a job, waits for a terminal state, and collects
STDOUT/STDERR. It keeps the batch job record for audit, deletes the file set
after the run unless `--keep-file-set` is set, and never deletes the file set
when `--wait=false`. Batch jobs do not share WORK tables or macros.

Validate and run workflow plans:

```bash
viya-cli workflow validate --file ./examples/workflow.yaml
viya-cli workflow run --file ./examples/workflow.yaml
viya-cli workflow run --file ./examples/workflow.json -o json
viya-cli workflow run --file ./examples/workflow.yaml --session-mode isolated --max-parallel 4
viya-cli workflow run --file ./examples/workflow.yaml --artifact-dir ./artifacts/wf-001 -o json
```

Workflow files use a simple shape:

- `steps` at the top level run in serial order.
- A nested array inside `steps` runs its child work items in parallel with the workflow `maxParallel` cap.
- A `parallel` object gives per-group control: `parallel.steps`, `parallel.maxParallel`, and `parallel.sessionMode`.
- Each work item can define `name`, `file`/`work`/`path`, `code`, `log`, `listing`, `sessionMode`, and `variables`.
- `file`, `work`, and `path` are resolved relative to the workflow file directory.
- File-backed work items also receive `_SASPROGRAMFILE` and `_SASPROGRAMDIR` so SAS code can derive relative paths the same way the SAS VS Code extension does.
- `log` and `listing` are output artifact paths relative to the workflow file directory.
- `sessionMode` can be set on the workflow, in `defaults`, on a serial step, or on a `parallel` group. Do not set it on work items inside a parallel group.

Example with a controlled parallel group:

```yaml
version: 1
name: quality-check
sessionMode: auto
maxParallel: 2
steps:
  - name: prepare
    file: sas/prepare.sas
  - parallel:
      maxParallel: 4
      sessionMode: isolated
      steps:
        - name: profile-customers
          file: sas/profile_customers.sas
        - name: profile-orders
          file: sas/profile_orders.sas
  - name: publish
    file: sas/publish.sas
```

See `workflow.schema.json` and `workflow-user.schema.json` for the supported fields.

## Command boundaries

The commands map to different SAS Viya execution models. Pick the narrowest one
that matches the task.

| Command | Execution model | Session/file set | Typical use |
| --- | --- | --- | --- |
| `run` | One synchronous Compute job in a transient session, with diagnostics and an optional artifact bundle | Session created and deleted per call; `--session-id` reuses; `--keep-session` keeps | Ad hoc code, quick checks, QC gates, agent tool calls |
| `workflow` | Client-side plan: one Compute job per step, serial and parallel groups | Mode-controlled sessions; see `sessionMode` | Repeatable multi-file project orchestration |
| `jobs` | SAS Viya Job Execution service (`/jobExecution/jobs`) | No Compute session; the job is a persisted service resource | Asynchronous, service-managed submissions |
| `batch` | SAS Viya Batch service (`/batch/...`) | Requires a batch file set and batch context; isolated process per job | Kubernetes-launched batch programs, cold-start isolation |

### Batch vs. Job Execution

They look similar from a shell (`submit`, poll, read output), but they are not
interchangeable:

- `jobs submit` takes SAS code inline and creates a Job Execution job. The
  service owns the job definition and log; there is no file set upload.
- `batch` requires a batch context, a file set, and a program file uploaded into
  that file set. Output arrives as STDOUT/STDERR through the Batch API, and
  output/log/list files live in the file set. Batch runs are isolated processes,
  so they cannot reuse WORK tables or macro state across jobs.
- Use `jobs` for service-managed asynchronous SAS execution. Use `batch` when
  the deployment expects the Batch service, when code and companion input files
  must travel together, or when the job must run as an isolated launcher process.

### Viya-native steps and flows

SAS Studio flows, job flows, and other Viya-native step/flow objects are
server-side artifacts. `viya-cli` does not create, edit, upload, or execute
those objects. `viya-cli workflow` is a local YAML/JSON plan executed by this
CLI through the Compute API; it is not a Viya flow definition and produces no
Viya flow object. If a task requires editing or running a Viya-native flow, use
the Viya UI or the corresponding service API rather than `workflow`.

## Agent Integration

Agents should treat this CLI as a tool with one primary synchronous execution
operation:

```bash
viya-cli run --file path/to/program.sas
```

Use `-code` for generated short programs and `-file -` when the agent streams
code through stdin. Use `-o json` for machine parsing, then inspect:

- `ok`
- `state`
- `jobConditionCode`
- `log`
- `listing`
- `artifactDir`
- `error`

Use `viya-cli jobs submit` when the user explicitly wants asynchronous Job
Execution service behavior. Use `viya-cli batch run` when the deployment expects
the Batch service or the program needs its own isolated batch file set. Use
`viya-cli workflow run` when the user wants a repeatable project workflow with
multiple Compute jobs and explicit session control.

The CLI intentionally does not print secrets and is designed to be called from
modern agent frameworks, shell tools, or MCP-style wrappers.

## Agent Skill

This directory includes an agent skill guide at `SKILLS.md`. Keep it in this
repository as the documented agent workflow for `viya-cli`.

Remaining sas-mcp-server replacement work is tracked in `todo.md`. Runtime
execution for this example is Go-only and goes through `viya-cli`.
