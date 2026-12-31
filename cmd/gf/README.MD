English | [简体中文](README.zh_CN.MD)

# gf

`gf` is a powerful CLI tool for building [GoFrame](https://goframe.org) application with convenience.

## 1. Install

## 1) PreCompiled Binary

You can also install `gf` tool using pre-built binaries: <https://github.com/gogf/gf/releases>

1. `Mac` & `Linux`

   ```shell
    wget -O gf https://github.com/gogf/gf/releases/latest/download/gf_$(go env GOOS)_$(go env GOARCH) && chmod +x gf && ./gf install -y && rm ./gf
   ```

   > If you're using `zsh`, you might need rename your alias by command `alias gf=gf` to resolve the conflicts between `gf` and `git fetch`.

2. `Windows`
   Manually download, execute in command line it and then follow the instruction.

3. Database support

   | DB | builtin support | remarks |
   | --- | --- | --- |
   | `mysql` | yes | - |
   | `mariadb` | yes | - |
   | `tidb` | yes | - |
   | `mssql` | yes | - |
   | `oracle` | yes | - |
   | `pgsql` | yes | - |
   | `sqlite` | yes | - |
   | `sqlitecgo` | no | 32-bit `sqlite`: import in `cmd_gen_dao.go` and rebuild. |
   | `clickhouse` | yes | - |
   | `dm` | no | Import in `cmd_gen_dao.go` and rebuild. |

## 2) Manually Install

```shell
go install github.com/gogf/gf/cmd/gf/v2@latest # latest version
go install github.com/gogf/gf/cmd/gf/v2@v2.5.5 # certain version(should be >= v2.5.5)
```

## 2. Commands

The `gf` commands are grouped into three categories: project and runtime, code generation, and environment and helpers.

### 2.1 Project and runtime

| Command | Description |
| --- | --- |
| `gf init` | Create and initialize an empty `GoFrame` project |
| `gf run` | Run Go code with hot-compiled-like behavior, rebuilding and restarting on change |
| `gf build` | Cross-build the project for multiple platforms and architectures |
| `gf pack` | Pack any file or directory into a resource file or Go source file |
| `gf docker` | Build a Docker image for the current project |
| `gf up` | Upgrade the `GoFrame` version or tool version in the current project |

### 2.2 Code generation

| Command | Description |
| --- | --- |
| `gf gen dao` | Generate `dao`, `do` and `entity` code from database tables |
| `gf gen ctrl` | Parse `api` definitions and generate controller and SDK code |
| `gf gen service` | Deprecated. Parse structs and methods in packages and generate `service` interface files. Maintain business module packages directly under `service` |
| `gf gen pb` | Parse `proto` files and generate protobuf code |
| `gf gen pbentity` | Generate `entity` message files in protobuf3 format |
| `gf gen enums` | Parse Go files in the project and generate enum definition files |

### 2.3 Environment and helpers

| Command | Description |
| --- | --- |
| `gf env` | Show current Golang environment variables |
| `gf fix` | Auto-fix code after upgrading to a new `GoFrame` version |
| `gf tpl` | Template parsing and building |
| `gf doc` | Download Chinese/English/bilingual GoFrame docs interactively, reusing local copies, and run locally |
| `gf install` | Install the `gf` binary to the system (may require admin permission) |
| `gf version` | Show version information of the current binary |
| `gf agents` | Link local AI coding-agent paths to `.agents` and `AGENTS.md` |
| `gf mcp` | Start an MCP server over stdio for AI coding agents |

### 2.4 MCP server

`gf mcp` starts a local [MCP](https://modelcontextprotocol.io) server over stdio. It exposes a reviewed allowlist of commands with schemas generated from the CLI command tree. Interactive and long-running commands are not exposed. Tools carry MCP annotations derived from their risk classes: read-only, modifies project files, or depends on external services. Composite workflow tools such as `gf_workflow_init_project` and `gf_workflow_sync_api` combine validated single-command steps and return follow-up suggestions.

```shell
gf mcp --root /path/to/your/project --timeout 2m
```

- `--root` sets the directory boundary for both tool working directories and generated output files. It defaults to the startup directory.
- `--timeout` sets the maximum duration for one tool call. It defaults to `2m`.
- Each tool accepts an optional `cwd` argument. Relative paths resolve against `--root`, and directories outside the root are rejected.
- Generation tools support `dryRun` to return `plannedChanges` without writing files, and `overwrite` to explicitly allow replacing existing generated files. Paths outside `--root`, including symlink escapes, are rejected before writing. Direct `gf` CLI usage keeps its existing overwrite behavior.
- Tool results are JSON text containing `exitCode`, `stdout`, `stderr`, `timedOut` and an optional `error`. Generation tools also return `artifacts`, `steps` and optional `plannedChanges`/`nextSteps`.
- Set `GF_MCP_LOG_LEVEL=info` (or `debug`) to emit structured diagnostic logs with tool name, duration, exit code and error on stderr. Protocol stdout is never used for logs.
- `gf_run_start`, `gf_run_status`, `gf_run_logs` and `gf_run_stop` expose `gf run` runtime control without keeping one tool call open for streaming logs. `gf_run_start` discovers an existing `gf run --control` session or starts a managed `gf run -control=true` child for the working directory, rejects duplicate sessions in the same workspace, and returns immediately with `taskId` and initial `run` status. `gf_run_status` returns `phase`, `build` (including compiler `errors`), `pid`, `port` and `restartCount`; `gf_run_logs` takes `cursor`/`limit` and returns `logs` with `nextCursor` and `truncated`; `gf_run_stop` requests stop, cleans up the managed process tree and confirms `stopped: true` with the final `run` status. Managed sessions are stopped when `gf mcp` exits; sessions started manually in another terminal are discovered through loopback discovery metadata and are never started twice. `gf run` itself remains excluded from the regular command allowlist.

`gf run --control` enables an optional local control endpoint that remains disabled by default. It binds only to `127.0.0.1`, requires a random bearer token and the workspace root on every request, and publishes discovery metadata in the system temporary directory. The endpoint exposes structured runtime state (`building`, `running`, `crashed`, `stopped`, latest build result and compiler errors, PID, detected port, restart count), incremental logs with a cursor, and stop requests. `gf run` also enforces a single instance per workspace, ignores temporary and hidden agent directories plus output binaries when watching files, and terminates the complete application process tree on stop.

Example `.mcp.json` for an MCP client:

```json
{
  "mcpServers": {
    "goframe": {
      "command": "gf",
      "args": ["mcp", "--root", "/path/to/your/project", "--timeout", "2m"]
    }
  }
}
```

The directory and output checks limit where commands run and where known generation outputs are written. They do not provide operating-system-level isolation or a cross-platform sandbox; external tools invoked by commands (for example `protoc`) still run as normal host processes. Stronger isolation is deferred until an output path cannot be covered at the command layer. Command tool execution remains serialized because one process serves the stdio connection, while short run control calls use the loopback control endpoint.

### 2.5 Full help output

```shell
$ gf -h
USAGE
    gf COMMAND [OPTION]

COMMAND
    up         upgrade GoFrame version/tool to latest one in current project
    env        show current Golang environment variables
    fix        auto fixing codes after upgrading to new GoFrame version
    run        running go codes with hot-compiled-like feature
    gen        automatically generate go files for dao/do/entity/pb/pbentity
    tpl        template parsing and building commands
    init       create and initialize an empty GoFrame project
    pack       packing any file/directory to a resource file, or a go file
    build      cross-building go project for lots of platforms
    docker     build docker image for current GoFrame project
    install    install gf binary to system (might need root/admin permission)
    version    show version information of current binary
    doc        download GoFrame docs interactively and run locally
    agents     link local AI coding-agent paths to .agents and AGENTS.md
    mcp        start an MCP server over stdio

OPTION
    -y, --yes       all yes for all command without prompt ask
    -v, --version   show version information of current binary
    -d, --debug     show internal detailed debugging information
    -h, --help      more information about this command

ADDITIONAL
    Use "gf COMMAND -h" for details about a command.
```

## 3. FAQ

### 1). Command `gf run` returns `pipe: too many open files`

Please use `ulimit -n 65535` to enlarge your system configuration for max open files for current terminal shell session, and then `gf run`.
