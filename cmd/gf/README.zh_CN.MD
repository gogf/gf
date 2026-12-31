[English](README.MD) | 简体中文

# gf

`gf`是一个强大的 CLI 工具，用于便捷地构建 [GoFrame](https://goframe.org) 应用程序。

## 1. 安装

## 1）预编译二进制文件

您也可以使用预构建的二进制文件安装`gf`工具：<https://github.com/gogf/gf/releases>

1. `Mac` & `Linux`

   ```shell
    wget -O gf https://github.com/gogf/gf/releases/latest/download/gf_$(go env GOOS)_$(go env GOARCH) && chmod +x gf && ./gf install -y && rm ./gf
   ```

   > 如果您使用`zsh`，您可能需要通过命令`alias gf=gf`重命名别名以解决`gf`和`git fetch`之间的冲突。

2. `Windows`
   手动下载，在命令行中执行，然后按照说明操作。

3. 数据库支持

   | 数据库 | 内置支持 | 说明 |
   | --- | --- | --- |
   | `mysql` | 是 | - |
   | `mariadb` | 是 | - |
   | `tidb` | 是 | - |
   | `mssql` | 是 | - |
   | `oracle` | 是 | - |
   | `pgsql` | 是 | - |
   | `sqlite` | 是 | - |
   | `sqlitecgo` | 否 | 32 位`sqlite`：在`cmd_gen_dao.go`中导入后重新构建。 |
   | `clickhouse` | 是 | - |
   | `dm` | 否 | 在`cmd_gen_dao.go`中导入后重新构建。 |

## 2）手动安装

```shell
go install github.com/gogf/gf/cmd/gf/v2@latest # 最新版本
go install github.com/gogf/gf/cmd/gf/v2@v2.5.5 # 特定版本(应该 >= v2.5.5)
```

## 2. 命令

`gf`命令按用途分为三组：项目与运行、代码生成、环境与辅助。

### 2.1 项目与运行

| 命令 | 说明 |
| --- | --- |
| `gf init` | 创建并初始化一个空的`GoFrame`项目 |
| `gf run` | 以热编译方式运行`Go`代码，修改后自动重新编译并重启 |
| `gf build` | 交叉编译项目，支持多平台与多架构 |
| `gf pack` | 将任意文件或目录打包为资源文件或`Go`源码文件 |
| `gf docker` | 为当前项目构建`Docker`镜像 |
| `gf up` | 升级当前项目中的`GoFrame`版本或工具版本 |

### 2.2 代码生成

| 命令 | 说明 |
| --- | --- |
| `gf gen dao` | 根据数据库表结构生成`dao`、`do`、`entity`代码 |
| `gf gen ctrl` | 解析`api`定义，生成控制器与`SDK`代码 |
| `gf gen service` | 已废弃。解析包内结构体与方法，生成`service`接口文件。请在`service`目录下直接维护业务模块包 |
| `gf gen pb` | 解析`proto`文件，生成`protobuf`代码 |
| `gf gen pbentity` | 生成`protobuf3`格式的`entity`消息文件 |
| `gf gen enums` | 解析项目中的`Go`文件，生成枚举定义文件 |

### 2.3 环境与辅助

| 命令 | 说明 |
| --- | --- |
| `gf env` | 查看当前`Golang`环境变量 |
| `gf fix` | 升级`GoFrame`版本后自动修复代码 |
| `gf tpl` | 模板解析与构建 |
| `gf doc` | 交互式下载中文/英文/双语`GoFrame`文档，优先复用本地副本并在本地运行 |
| `gf install` | 安装`gf`二进制到系统（可能需要管理员权限） |
| `gf version` | 查看当前二进制版本信息 |
| `gf agents` | 将本地 AI 编码助手路径链接到`.agents`与`AGENTS.md` |
| `gf mcp` | 通过 stdio 为 AI 编码助手启动 MCP 服务器 |

### 2.4 MCP 服务器

`gf mcp`通过 stdio 启动本地 [MCP](https://modelcontextprotocol.io) 服务器。工具来自经过核对的命令白名单，参数结构从 CLI 命令树生成；交互式和长时运行命令不开放。工具会根据风险分类带上 MCP 注解，区分只读、修改项目文件和依赖外部服务。`gf_workflow_init_project`、`gf_workflow_sync_api`等复合工作流工具会按顺序调用经过校验的单命令步骤，并返回后续建议。

```shell
gf mcp --root /path/to/your/project --timeout 2m
```

- `--root`同时限制工具工作目录和生成输出文件的范围，默认使用启动目录。
- `--timeout`限制单次工具调用的最长时间，默认`2m`。
- 每个工具都支持可选的`cwd`参数，相对路径基于`--root`解析，越出根目录的路径会被拒绝。
- 生成工具支持`dryRun`，只返回`plannedChanges`而不写文件；支持`overwrite`显式允许覆盖已有生成文件。写入前会拒绝越出`--root`的路径（包括符号链接逃逸）。直接使用`gf`命令行时保持原有覆盖行为。
- 工具结果为 JSON 文本，包含`exitCode`、`stdout`、`stderr`、`timedOut`和可选的`error`；生成工具还会返回`artifacts`、`steps`以及可选的`plannedChanges`/`nextSteps`。
- 设置`GF_MCP_LOG_LEVEL=info`（或`debug`）可在 stderr 输出结构化诊断日志，记录工具名称、耗时、退出码和错误；协议 stdout 不会写入日志。
- `gf_run_start`、`gf_run_status`、`gf_run_logs`、`gf_run_stop`提供`gf run`运行态控制，不占用一次工具调用持续等待日志流。`gf_run_start`会先发现已存在的`gf run --control`会话，否则为当前工作目录启动受管的`gf run -control=true`子进程；同一工作区的重复会话会被拒绝，启动后立即返回`taskId`和初始`run`状态。`gf_run_status`返回`phase`、`build`（包含编译`errors`）、`pid`、`port`和`restartCount`；`gf_run_logs`接受`cursor`/`limit`并返回带`nextCursor`和`truncated`的`logs`；`gf_run_stop`请求停止、清理受管进程树并返回`stopped: true`和最终`run`状态。`gf mcp`退出时会停止自己启动的受管会话；其他终端手动启动的会话通过本机发现信息识别，不会重复启动。`gf run`本身仍不进入常规命令白名单。

`gf run --control`可启用可选的本地控制接口，默认关闭。接口只监听`127.0.0.1`，每个请求都必须携带随机令牌和工作区根目录，并在系统临时目录发布发现信息。接口提供结构化运行态（`building`、`running`、`crashed`、`stopped`、最近构建结果与编译错误、PID、检测到的端口、重启次数）、基于游标的增量日志以及停止请求。`gf run`还会保证同一工作区单实例，监听文件时忽略临时目录、隐藏的 Agent 工作目录和输出二进制，停止时清理完整应用进程树。

MCP 客户端配置示例`.mcp.json`：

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

目录和输出检查只约束命令执行目录以及已知生成输出路径，不提供操作系统级隔离或跨平台沙箱；命令调用的外部工具（例如`protoc`）仍作为普通宿主机进程执行。如果后续发现命令层无法覆盖的输出路径，再评估引入更强隔离。一个进程服务一条 stdio 连接，命令工具调用仍需串行执行；运行态短调用通过本机控制接口访问。

### 2.5 完整帮助输出

```shell
$ gf -h
用法
    gf 命令 [选项]

命令
    up         升级项目中的 GoFrame 版本/工具到最新版本
    env        显示当前 Golang 环境变量
    fix        升级到新 GoFrame 版本后自动修复代码
    run        运行 go 代码，具有热编译功能
    gen        自动生成 dao/do/entity/pb/pbentity 的 go 文件
    tpl        模板解析和构建命令
    init       创建并初始化一个空的 GoFrame 项目
    pack       将任何文件/目录打包到资源文件或 go 文件
    build      为多个平台交叉编译 go 项目
    docker     为当前 GoFrame 项目构建 docker 镜像
    install    将 gf 二进制文件安装到系统(可能需要 root/admin 权限)
    version    显示当前二进制文件的版本信息
    doc        交互式下载 GoFrame 文档并在本地运行
    agents     将本地 AI 编码助手路径软链到`.agents`和`AGENTS.md`
    mcp        通过 stdio 启动 MCP 服务器

选项
    -y, --yes       对所有命令都使用 yes，不再提示
    -v, --version   显示当前二进制文件的版本信息
    -d, --debug     显示内部详细的调试信息
    -h, --help      显示此命令的更多信息

附加信息
    使用 "gf 命令 -h" 获取有关命令的详细信息。
```

## 3. 常见问题

### 1）．命令`gf run`返回`pipe: too many open files`

请使用`ulimit -n 65535`扩大系统配置以增加当前终端 shell 会话的最大打开文件数，然后再运行`gf run`。
