---
name: clinical-stats
description: Run, debug, and audit SAS clinical statistical programs on SAS Viya with viya-cli. Use for SDTM/ADaM checks, TLF generation, log review, and reproducible submission artifacts.
---

# Clinical Statistics with viya-cli

Use `viya-cli` to execute SAS programs on SAS Viya Compute, inspect logs, and
capture auditable artifacts. This skill supports statistical programming work;
it is not a validated system by itself.

## Safety and compliance

- Never put PHI, patient identifiers, credentials, tokens, or tenant URLs in
  prompts, commands, source files, logs, or issue reports.
- Run only in an environment your organization has qualified. GxP, 21 CFR Part
  11, GDPR, and submission validation are deployment responsibilities.
- Always review generated code and logs before using results in a submission.
  Keep a human statistical programmer and QC reviewer in the loop.
- Impact analyses, double programming, and final TLF QC remain separate
  validated processes.
- Artifacts may contain study data. Store them in an approved location with
  access control and retention rules.

## Prerequisites

```bash
cd examples/viya-cli
go install .

viya-cli --help
viya-cli debug --help
```

Configuration comes from flags, environment variables, or
`~/.sas/config.json` and `~/.sas/credentials.json`. Prefer an access token from
a secret manager over command-line credentials.

## Run and debug a program

```bash
viya-cli debug --file program.sas -o json --artifact-dir ./artifacts/run-001
```

For an inline check:

```bash
viya-cli debug \
  --code "proc print data=sashelp.class(obs=5); run;" \
  --include-notes -o json
```

The JSON result includes:

- `ok`, `state`, `jobConditionCode`
- `diagnostics`: `{severity, line, message}` entries for ERROR/WARNING/NOTE
- `log`, `listing` when `--include-output` is enabled (default)
- `artifactDir` when artifacts are written
- `warnings` for non-fatal retrieval issues

Use `--fail-on-warning` when a clean log is required for a QC gate.

## Artifacts for traceability

`--artifact-dir` writes:

```text
program.sas
log.txt
listing.txt
result.json
manifest.json
```

`manifest.json` records UTC creation time, SHA-256 hashes for program/log/listing,
Compute context/session/job IDs, terminal state, condition code, and diagnostic
count. Archive the whole directory; do not edit archived logs.

A typical submission-oriented loop:

1. Write or generate the SAS program.
2. Run `viya-cli debug --file ... --artifact-dir ... -o json`.
3. Inspect diagnostics and condition code.
4. Fix the program; rerun into a new artifact directory.
5. Record the accepted artifact directory in the study's QC record.
6. Run the organization's approved double-programming/comparison process.

## Common clinical workflows

### ADaM/SDTM checks

Run `PROC CONTENTS`, `PROC COMPARE`, frequency checks, and controlled-terminology
checks in Compute. Keep the program and log with the artifact bundle.

### TLF generation

Use ODS destinations supported by the Compute context. Prefer explicit output
paths under an approved study directory. Download generated outputs through the
Viya Files Service when they must leave Compute.

### Log review

Treat `ERROR` as blocking. Review `WARNING` deliberately; use
`--fail-on-warning` when the QC plan requires zero warnings. `NOTE` lines are
available with `--include-notes` but can be noisy.

### Reprocessing

Record the context ID/name, SAS program hash, session ID, job ID, and terminal
state from the manifest. A rerun must use a new artifact directory.

## Agent operating rules

- Prefer `-o json`; parse fields instead of scraping text.
- Do not claim a program passed because the job state is `completed`; inspect
  diagnostics, condition code, log, and expected outputs.
- Do not invent SAS Viya endpoints or macro variables. Inspect existing programs
  and `viya-cli --help` first.
- If authentication, context resolution, or artifact writing fails, stop and
  report the structured error; do not retry with guessed credentials.
- Use `viya-cli files`, `viya-cli cas`, and `viya-cli reports` for artifact and
  data discovery when the workflow requires it.
