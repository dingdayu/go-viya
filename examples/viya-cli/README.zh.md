# viya-cli

[![English](https://img.shields.io/badge/docs-English-blue)](README.md)

`viya-cli` 是一个小巧的 CLI 示例，适用于需要在 SAS Viya 上执行 SAS 代码、发现和管理 CAS 数据资产、使用 Viya 文件、提交异步作业执行或 Batch 作业以及编排基于 Compute 的工作流计划的代理框架。

它通过命令行标志、环境变量和本地 SAS CLI 风格的文件读取配置：

- `~/.sas/config.json`
- `~/.sas/credentials.json`
- `~/.viya-cli/workflow.yaml` 或 `~/.viya-cli/workflow.json`（用户级工作流默认值）

解析器接受简单的顶级键和常见的配置文件容器，如 `profiles`、`contexts` 和 `credentials`。

项目工作流文件与用户工作流配置是分开的：

- 项目工作流文件描述一次运行、其 DAG 形状、Compute 上下文默认值、文件路径和输出产物。
- 用户工作流配置提供用户级的 Compute 上下文默认值、`autoexec`、`preCode`、`postCode` 和非机密变量。
- 项目工作流的 `contextId`/`contextName` 会覆盖该运行的用户工作流上下文默认值。

## 安装

从仓库根目录：

```bash
cd examples/viya-cli
go install .
```

或者在同一目录中不安装直接运行：

```bash
go run . run --code "data _null_; put 'hello from viya-cli'; run;"
```

## 配置

环境变量会覆盖 `~/.sas` 文件：

```bash
export VIYA_BASE_URL="https://example.viya.sas.com"
export VIYA_CLIENT_ID="go-viya"
export VIYA_USERNAME="my-user"
export VIYA_PASSWORD="my-password"
export VIYA_COMPUTE_CONTEXT_NAME="SAS Job Execution compute context"
```

支持的认证输入：

- `VIYA_ACCESS_TOKEN` / `SAS_ACCESS_TOKEN`
- `VIYA_CLIENT_ID` 和 `VIYA_CLIENT_SECRET`
- `VIYA_USERNAME` 和 `VIYA_PASSWORD`，可选配 `VIYA_CLIENT_ID` 和 `VIYA_CLIENT_SECRET`

支持的配置输入：

- `VIYA_BASE_URL`、`SAS_VIYA_URL`、`SAS_SERVICES_ENDPOINT` 或 `SAS_BASE_URL`
- `VIYA_COMPUTE_CONTEXT_ID` 或 `VIYA_COMPUTE_CONTEXT_NAME`
- `VIYA_PROFILE` 或 `SAS_PROFILE`

等效的值也可以通过标志传递，如 `-base-url`、`-context-id`、`-context-name`、`-username`、`-password` 和 `-access-token`。

工作流命令标志接受相同的连接设置，外加 `--max-parallel`、`--keep-session`、`--include-output` 和 `--user-config`。

## 用法

执行内联 SAS 代码：

```bash
viya-cli run --code "data _null_; put 'hello'; run;"
```

执行本地 SAS 程序：

```bash
viya-cli run --file ./program.sas
```

从标准输入读取 SAS 代码：

```bash
cat ./program.sas | viya-cli run --file -
```

执行后保持 Compute 会话：

```bash
viya-cli run --file ./program.sas --keep-session
```

命令在失败时以非零状态退出。默认输出控制台友好的文本。当代理或脚本需要完整的机器可读结果时，使用 `-o json`，包括 Compute 上下文、会话、作业、最终状态、条件代码、诊断、日志文本和列表文本。

使用 `run` 获取诊断并生成可审计产物：

```bash
viya-cli run --file ./program.sas -o json
viya-cli run --file ./program.sas --artifact-dir ./artifacts/run-001 -o json
viya-cli run --code "proc print data=sashelp.class(obs=5); run;" --include-notes
viya-cli run --file ./program.sas --fail-on-warning -o json
```

`run` 返回 ERROR/WARNING 诊断（`--include-notes` 时包含 NOTE）以及 log/listing。
使用 `--artifact-dir` 会写入 `program.sas`、`log.txt`、`listing.txt`、
`result.json` 和 `manifest.json`（`kind` 为 `run`）；manifest 记录 SHA-256、
context/session/job ID、状态、condition code 和诊断数量。`--fail-on-warning`
会在仅有 warning 时失败；失败的运行同样会留下可追溯的 program 和日志。

`workflow run` 的产物包括 `manifest.json`、`result.json`、计划文件副本，以及每个
step 的 `steps/NN-name/{program,log,listing,result}`。manifest 记录计划与 step 的
SHA-256、session、job ID、状态和 condition code。

安装或查看内置 agent skill：

```bash
viya-cli skills list
viya-cli skills install --dir ./skills
viya-cli skills install --dir ~/.config/opencode/skills
viya-cli skills install --dir .claude/skills
```

`clinical-stats` skill 记录了 run/artifact 工作流、安全规则，以及常见的
SDTM/ADaM/TLF 任务。


### Runtime 与 session 语义

- `run` 执行 SAS 并返回 ERROR/WARNING 诊断（`--include-notes` 时包含 NOTE）；
  它不是交互式断点调试器，也没有本地 SAS 语法 dry-run。
- 每次 `run` 默认新建 Compute session，结束后删除；`--keep-session`
  会保留 session。
- `--session-id <id>` 复用已有 Compute session，CLI 不会删除调用方提供的 session。
  用它可以让多段代码共享 WORK 表和全局宏变量。
- `workflow` 每个 step 一个 Compute job。session 行为由 `sessionMode` /
  `--session-mode` 控制：
  - `auto`（默认）：串行 step 共享工作流 session，每个并行分支使用独立 session。
  - `shared`：所有 step 共享一个 session，并行组退化为逐个执行。
  - `isolated`：每个 step（无论串行还是并行）都使用独立 session。
  `--max-parallel` 限制隔离组的并发数，`parallel.maxParallel` 可覆盖单个组。
- 每次运行创建的 session 都记录在结果的 `sessions` 字段中，包括角色、是否保留、
  是否删除。
- 保留或中断运行留下的 session 可用以下命令回收：
  `viya-cli session list|get|delete|cleanup`。`cleanup` 必须提供
  `--filter-name`、`--older-than` 或两者，避免误删全部可见 session。

发现 CAS 服务器、caslibs、表、列和示例行：

```bash
viya-cli cas servers
viya-cli cas caslibs --server cas-shared-default
viya-cli cas tables --server cas-shared-default --caslib Public
viya-cli cas table-info --server cas-shared-default --caslib Public --table HMEQ
viya-cli cas columns --server cas-shared-default --caslib Public --table HMEQ
viya-cli cas rows --server cas-shared-default --caslib Public --table HMEQ --limit 25
```

CAS 发现命令默认输出表格文本。使用 `-o json` 在成功时输出 `{ "ok": true, "data": ... }`，在失败时输出 `{ "ok": false, "error": "..." }`。

上传和提升 CAS 数据：

```bash
viya-cli data upload-csv --server cas-shared-default --caslib Public --table HMEQ_UPLOAD --file ./hmeq.csv
cat ./hmeq.csv | viya-cli data upload-csv --server cas-shared-default --caslib Public --table HMEQ_UPLOAD --file -
viya-cli data promote --server cas-shared-default --caslib Public --table HMEQ_UPLOAD
```

使用 Viya 文件服务：

```bash
viya-cli files list --limit 50
viya-cli files list --filter-name report
viya-cli files upload --name report.txt --file ./report.txt --content-type text/plain
viya-cli files download --id file-id
```

提交和检查作业执行服务作业：

```bash
viya-cli jobs submit --code "proc options; run;" --name options-check
viya-cli jobs submit --file ./program.sas --context-name "SAS Job Execution compute context"
viya-cli jobs list --limit 20

viya-cli reports list --limit 20
viya-cli reports get --id report-id
viya-cli jobs status --id job-id
viya-cli jobs log --id job-id
viya-cli jobs cancel --id job-id
```

运行和检查 SAS Viya Batch 服务作业：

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

Batch 底层原语：

```bash
viya-cli batch file-set create --context-id batch-context-id
viya-cli batch file upload --file-set fs-id --name program.sas --file ./program.sas
viya-cli batch files --file-set fs-id
viya-cli batch submit --file-set fs-id --program program.sas --wait --include-output
viya-cli batch file download --file-set fs-id --name program.log --out ./program.log
viya-cli batch file-set delete --id fs-id
```

`batch run` 是便捷路径：创建 file set、上传程序、提交作业、等待结束并收集
STDOUT/STDERR。作业记录会保留用于审计；默认在结束后删除 file set，除非指定
`--keep-file-set`；`--wait=false` 时不会删除 file set。Batch 作业之间不共享
WORK 表和宏变量。

验证和运行工作流计划：

```bash
viya-cli workflow validate --file ./examples/workflow.yaml
viya-cli workflow run --file ./examples/workflow.yaml
viya-cli workflow run --file ./examples/workflow.json -o json
viya-cli workflow run --file ./examples/workflow.yaml --session-mode isolated --max-parallel 4
viya-cli workflow run --file ./examples/workflow.yaml --artifact-dir ./artifacts/wf-001 -o json
```

工作流文件使用简单的结构：

- 顶层的 `steps` 按顺序运行。
- `steps` 内的嵌套数组是并行组，受工作流 `maxParallel` 限制。
- `parallel` 对象提供组级控制：`parallel.steps`、`parallel.maxParallel` 和
  `parallel.sessionMode`。
- 每个工作项可以定义 `name`、`file`/`work`/`path`、`code`、`log`、`listing`、
  `sessionMode` 和 `variables`。并行组内的工作项不要设置 `sessionMode`。
- `file`、`work` 和 `path` 相对于工作流文件目录解析。
- 基于文件的工作项还会接收 `_SASPROGRAMFILE` 和 `_SASPROGRAMDIR`，以便 SAS 代码可以像 SAS VS Code 扩展那样推导相对路径。
- `log` 和 `listing` 是相对于工作流文件目录的输出产物路径。
- `sessionMode` 可以设置为工作流级、`defaults`、串行 step 级或 `parallel` 组级。

支持字段请参见 `workflow.schema.json` 和 `workflow-user.schema.json`。

## 命令边界

这些命令对应不同的 SAS Viya 执行模型，应选择最贴合任务的一种。

| 命令 | 执行模型 | session / file set | 典型用途 |
| --- | --- | --- | --- |
| `run` | 一个同步 Compute job，临时 session，包含诊断和可选 artifact | 每次调用创建并删除；`--session-id` 复用；`--keep-session` 保留 | 临时代码、快速检查、QC 门禁、代理调用 |
| `workflow` | 客户端计划：每个 step 一个 Compute job，支持串行/并行组 | 由 `sessionMode` 控制 | 可重复的多文件项目编排 |
| `jobs` | Job Execution 服务 | 无 Compute session；作业是持久化服务资源 | 服务管理的异步提交 |
| `batch` | Batch 服务 | 需要 batch context 和 file set；每个作业独立进程 | Kubernetes 启动的批处理、冷启动隔离 |

Batch 与 Job Execution 从命令行看很像（提交、轮询、读输出），但不能互换：
`jobs submit` 接收内联代码，没有 file set；`batch` 需要 batch context、file set
和上传的程序文件，输出通过 STDOUT/STDERR 和 file set 中的文件获取，且作业之间
不共享 WORK/宏。

SAS Studio flow、job flow 等 Viya 原生 step/flow 是服务端对象。`viya-cli` 不创建、
编辑、上传或执行这些对象；`viya-cli workflow` 是本地 YAML/JSON 计划，通过
Compute API 执行，不会生成 Viya flow 对象。需要操作原生 flow 时请使用 Viya UI
或对应服务 API。

## 代理集成

代理应将此 CLI 视为一个具有单一主同步执行操作的工具：

```bash
viya-cli run --file path/to/program.sas
```

对于生成的短程序使用 `-code`，当代理通过标准输入流式传输代码时使用 `-file -`。使用 `-o json` 进行机器解析，然后检查：

- `ok`
- `state`
- `jobConditionCode`
- `log`
- `listing`
- `artifactDir`
- `error`

当用户明确希望 Job Execution 服务的异步行为时，使用 `viya-cli jobs submit`。
当部署使用 Batch 服务，或程序需要独立的 batch file set 时，使用
`viya-cli batch run`。当用户希望运行可重复的多 Compute 作业项目并显式控制
session 时，使用 `viya-cli workflow run`。

CLI 有意不打印机密信息，设计为可从现代代理框架、Shell 工具或 MCP 风格的包装器中调用。

## 代理技能

此目录包含一个代理技能指南 `SKILLS.md`。请将其保留在此仓库中，作为 `viya-cli` 的文档化代理工作流。

剩余的 sas-mcp-server 替换工作跟踪在 `todo.md` 中。此示例的运行时执行仅使用 Go，通过 `viya-cli` 完成。
