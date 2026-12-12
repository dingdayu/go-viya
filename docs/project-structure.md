# Project Structure

This repository is intentionally flat at the root because the public package is
the product. Keep new code easy to discover from README examples, package docs,
and tests.

## Root Package

- Go package name: `viya`.
- Module path: `github.com/dingdayu/go-viya`.
- Root `*.go` files define the public client library. Avoid moving public API
  into nested packages unless a future design explicitly introduces that package
  boundary.
- Root `*_test.go` files should sit near the behavior they verify.

## Service Areas

The client grows around tested SAS Viya workflows rather than generated service
coverage.

- `doc.go`: package overview, construction, errors, concurrency, and scope.
- `client.go`, `request.go`, `errors.go`, `response.go`: construction, the
  shared request executor, typed errors, and response types.
- `default_client.go`, `token.go`: optional process-wide wiring and token
  providers.
- `telemetry.go`: OpenTelemetry instrumentation.
- `identities.go`, `configuration.go`: identity and configuration APIs.
- `batch_*.go`, `compute_*.go`, `cas_*.go`, `files.go`, `job_execution.go`,
  `reports.go`, `model_management.go`: focused service helpers.
- `page.go`, `wait.go`: pagination and waiter helpers.
- `batch_facade.go`, `compute_facade.go`, `identity_facade.go`,
  `files_facade.go`, `job_execution_facade.go`: additive service-facade groups;
  see [`service-facade.md`](service-facade.md).
- `internal/rest`: the only package that imports Resty; it owns HTTP
  construction, execution, retries, and request middleware.
- `examples/`: runnable examples and agent-facing CLI workflows.

## Documentation and Agent Guidance

- `README.md`: user-facing overview, quick start, supported features, and public
  examples.
- `llms.txt`: compact guide for AI agents and tooling.
- `AGENTS.md`: mandatory entry-point controls for all agent work.
- `SKILLS.md`: skills, technology concepts, and tools needed for stable
  open-source iteration.
- `docs/`: progressively disclosed engineering guidance for architecture, Go
  development, API design, and releases.
- `examples/viya-cli/SKILLS.md`: operational skill guide for the CLI example.

## Placement Rules

- Add new public endpoint helpers in the root package next to related service
  files.
- Add tests beside the implementation, using representative local HTTP servers
  rather than live SAS Viya dependencies.
- Add examples only when they clarify exported API usage or agent workflows.
- Add long-form engineering guidance under `docs/` and link it from
  `AGENTS.md` or `SKILLS.md` instead of expanding the entry-point files.
- Do not add generated clients, generated fixtures, or broad service trees unless
  a future change explicitly revises the project scope.
