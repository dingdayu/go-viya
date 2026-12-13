# viya-cli TODO

Goals and constraints for remaining sas-mcp-server replacement work.

## Goals

- Keep the runtime Go-only: all new capabilities should be implemented through the root `viya` package and exposed through `examples/viya-cli`.
- Preserve the CLI as the agent-facing contract: commands should default to useful console text, support `-o json` for machine parsing, and avoid printing secrets.
- Expand coverage incrementally beyond the implemented SAS execution and CAS discovery commands.
- Keep `SKILLS.md` aligned with every new command so agents know when and how to call it.

## Remaining Capabilities

- Reports CLI:
  - create report image jobs from `viya-cli`
- Model management CLI:
  - list/create/run AutoML projects
  - list model repository models
  - list MAS modules and score MAS module steps

## Constraints

- Public root-package additions must accept `context.Context`, use typed request/response structs where response shapes are stable, and return operation-specific errors with HTTP status when possible.
- Use `map[string]any` only for dynamic payloads such as scoring inputs, configuration-like bodies, or flexible service responses.
- Preserve Resty token middleware behavior and existing Compute execution output.
- Add focused tests for every new client method and CLI command, including method, path, query params, authentication propagation, response decoding, text output, `-o json` output, failure output, and URL escaping.
- Keep generated or user-provided SAS code free of credentials, tokens, tenant secrets, and customer data.
- Update `README.md` and `SKILLS.md` whenever new commands become available.

## Done

- Execute SAS code through `viya-cli run`.
- Discover CAS servers, caslibs, tables, table metadata, columns, and sample rows through `viya-cli cas ...`.
- Upload CSV data into CAS tables and promote CAS tables through `viya-cli data ...`.
- List, upload, and download Viya Files service files through `viya-cli files ...`.
- Submit, list, inspect, cancel, and retrieve logs for Job Execution jobs through `viya-cli jobs ...`.
- Validate and run Compute-based workflow plans through `viya-cli workflow ...`.
- Provide an agent skill guide that uses `viya-cli` instead of an MCP service.
- List Visual Analytics reports, get report metadata/definition, and create report image jobs through root `viya` package (`reports.go`).
- List and inspect Visual Analytics reports through `viya-cli reports list|get`.
- Return structured SAS log diagnostics, NOTE filtering, and a warning-based QC gate through `viya-cli run`, with auditable artifacts.
- Run SAS programs and workflow plans with `--artifact-dir` bundles and manifests.
- Control workflow serial/parallel execution and Compute session strategy with `sessionMode`, `maxParallel`, `--session-id`, and `--keep-session`, and reclaim sessions through `viya-cli session list|get|delete|cleanup`.
- Submit, inspect, cancel, delete, and clean up SAS Viya Batch jobs, file sets, files, contexts, and servers through `viya-cli batch ...`.
- Install the bundled `clinical-stats` agent skill through `viya-cli skills install`.
- List AutoML projects, create/run AutoML projects, list registered models, list MAS modules, and score MAS module steps through root `viya` package (`models.go`).
- Document prompt workflows (debug log, dataset exploration, data quality, statistical analysis, code optimization, macro building, report generation) as agent skills in `SKILLS.md`.
