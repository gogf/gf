---
name: gf-bench-compare
description: >-
  在 GoFrame（gogf/gf）仓库内做两个版本/提交之间的性能基准对比：请求级用公开 API 基准走完整 ServeHTTP（JSON、无 v 标签、Query、重复 key、Form 等场景），并发用 b.RunParallel 模板测 -cpu 梯度（1,2,4,… 到容器可用核数）的多核扩展（GOGC 对照与 mutex/block profile 做归因，正式数据不带 -cpuprofile），组件级用各包自带基准外加 gstr 等自建基准；两个干净 worktree、同一份基准代码、同容器交替采样，过滤校准样本与伪变化，归因到 PR，按用户选择只回复结论或输出不含本机信息的对比文档。
  仅当用户明确要求对比两个版本/提交（release、tag、branch、commit）的性能、分配或 allocs，或复盘某一年度的性能提升，或点名 gf-bench-compare 时使用；单次改动的回归基准、单个函数/包的 profile 分析、泛泛的性能咨询不要使用。开始测试前必须确认基线与目标版本、测试范围（请求级 / 请求级并发（b.RunParallel 多核扩展）/ 组件级，可组合；组件级全包筛选或指定包）以及输出形式（仅回复 / 仓库内文档 / 对外文档）；用户未明确给出时先用结构化选项询问（版本选项写当时真实的 tag/commit），不得自行假定，并发不默认勾选。禁止在脏工作区或不同基准代码上对比；ghash、grpool、有状态容器基准不得纳入结论。
  仅用于 GoFrame 仓库内的版本性能对比，必须由用户手动触发，禁止自动运行。
compatibility: 需要 git、Docker（官方 golang:1.25 镜像）、bash；容器需挂载模块缓存与构建缓存（任意 Docker 卷或宿主 GOMODCACHE/GOCACHE）；Windows Git Bash 下必须设置 MSYS_NO_PATHCONV=1。
---

# GF Bench Compare

比较 GoFrame 两个版本或提交的性能。结论必须来自“同一份基准代码 + 同容器交替采样 + 有效样本中位数”，每一条显著变化都要能归因到具体 PR；伪变化（被编译器消掉的基准、有状态基准、噪声）不得写进结论，确实存在的代价项要如实列出。

## 核心规则

1. 开始测试前确认三件事：版本（基线/目标）、测试范围（请求级 / 请求级并发（`RunParallel` 多核扩展）/ 组件级，可组合；组件级全包筛选或指定包）、输出形式（仅回复 / 仓库内对比文档 / 对外文档）。用户没说清就用结构化选项询问，版本选项写成真实的 tag/commit，不自行假定默认值（并发不默认勾选），也不擅自扩大/缩小范围或写文档。
2. 两个版本两个干净 worktree（`.worktree/perf-base`、`.worktree/perf-target`），精确 checkout 到 commit，不在脏工作区或本地分支状态上跑。
3. 两侧跑同一份基准代码：基准文件从目标侧同步到基线侧（只增加用例、不改原有用例），API 差异做等价改写，同步后先编译检查。
4. 固定同一容器环境，串行包执行（`-p 1`），两版交替轮次（A→B→B→A），期间不做其它重负载任务。
5. 先剔除 Go 基准校准样本，再取有效样本中位数；B/op、allocs/op 精确可比；CPU 以未改动包为噪声基线（±5~10%，并行锁基准 ±20%），差异 <10% 不算变化。
6. 伪变化不得写进结论（DCE 基准、有状态/全局累积基准、固定异步循环基准）；确实存在的代价项如实列出。
7. 每条显著变化都要归因到 PR 号与合并日期；可疑回归先 profile 或局部 A/B 验证。
8. 输出遵守第 7 节口径：先结论后数据；请求级注明脚手架并给净额；对外文档不含本机信息。

## 环境与目录约定

- 开始前先确认环境可用：`docker info` 正常、`docker run --rm golang:1.25 go version` 可运行（本地无镜像时首次会联网拉取）、当前仓库能建 git worktree、模块/构建缓存有可用挂载源（宿主 `GOMODCACHE`/`GOCACHE` 存在可挂载，或改用命名 Docker 卷）；任一不满足就停下告诉用户缺什么，不要继续。
- worktree：`.worktree/perf-base`、`.worktree/perf-target`；若 `.worktree` 未被 `.git/info/exclude`/`.gitignore` 排除，先加入排除或改用仓库外临时目录。
- 基准产物：`<TEMP>/gf2-bench/`（按本机临时目录自定，如 `/tmp/gf2-bench`、`$TEMP/gf2-bench`）；文件按 `<类型>-<side>-r<n>.txt` 命名（如 `ghttp-target-r1.txt`、`comp-base-r1.txt`、`focus-target-r2.txt`）。
- 本 skill 附带文件：`zz_alloc_investigate_test.go.txt`（请求级公开 API 基准）、`zz_parallel_bench_test.go.txt`（请求级并发 RunParallel 基准，依赖前者的负载与 handler）、`zz_gstr_bench_test.go.txt`（gstr.Parse 组件基准）、`parse_bench.py`（可选解析脚本，需要 Python 3）。
- 容器：统一 `golang:1.25` 镜像（两侧 go.mod 的 go 指令为 1.23/1.25，同一镜像即可）；挂 `<repo worktree>:/gf`、`<bench-out>:/out`、模块缓存/构建缓存（宿主 `GOMODCACHE`/`GOCACHE` 或命名 Docker 卷，卷不存在会自动建空卷、首次需联网）到 `/go/pkg/mod`、`/root/.cache/go-build`；`-w /gf -e TZ=Asia/Shanghai`。Git Bash 下先 `export MSYS_NO_PATHCONV=1`。
- 远端名以仓库实际配置为准（GoFrame 官方仓库常用 `upstream`，只有 `origin` 时替换）。

## 1. 确认基线、目标与范围

先问清楚三件事再动手：要对比的两个版本、测试范围（请求级 / 请求级并发 / 组件级，可多选；组件级全包筛选还是指定包，如 gjson、gconv；并发用 `b.RunParallel` 测 `-cpu` 梯度（1,2,4,… 到容器可用核数）的多核扩展，耗时更长，需用户明确勾选）、是否输出成文件（仅回复 / 仓库内文档 / 对外文档）。用户只说「对比一下性能」时，先 `git fetch <remote> --tags` 并用结构化选项让用户选（版本选项用真实版本号，不写占位符，如今年最早发行版 `v2.9.8`、最新发行 tag、远端 master、当前 HEAD 相对 merge-base）；不要套「最新 master vs 上一个版本」之类的默认值。

```bash
git fetch <remote> --tags
git tag --sort=creatordate | tail -20      # 给用户的候选版本
git log --oneline --first-parent <base>..<target> | wc -l   # 确认后先看变更规模
```

- 常见组合：基线 = 某个发行 tag（年度对比用今年最早发行版），目标 = 远端 master 或最新发行 tag；或某个 PR 分支相对其 merge-base。
- 用户没指定组件时，按变更范围给建议并让用户确认：`git log --oneline <base>..<target> -- <pkg>`、`git diff --stat <base> <target> -- <pkg> ':!*_test.go'`；默认推荐「请求级 + 组件级全包筛选」，并发不默认勾选。

## 2. 准备 worktree 与同步基准文件

```bash
git worktree add .worktree/perf-base <base> --detach
git worktree add .worktree/perf-target <target> --detach
```

找出两侧基准文件差异（比较 blob hash）：

```bash
git grep -l '^func Benchmark' <ref> -- '*_test.go' ':!contrib/*' ':!cmd/*' ':!examples/*'   # 两侧各自列出后比较
git rev-parse <ref>:<path>                           # 同路径比较 blob 是否一致
```

- identical：直接用。
- changed / only-target：把目标侧文件复制到基线侧（原有用例不变，新增用例一起带过去）；有 API 差异按基线签名等价改写。
- 已知 GoFrame 差异：v2.9.8 的 `gvalid.New()` 无参数（`gvalid_z_bench_check_test.go` 的 `New(true)` 改为 `New()`）；`net/ghttp/ghttp_z_bench_parse_test.go` 用内部 API 不能跨版本，请求级统一用公开 API 基准；`text/gstr` 没有上游基准，用附带的 `zz_gstr_bench_test.go.txt`。
- 编译检查：`go test <pkgs> -run '^$' -bench '^$'`。

## 3. 请求级基准（net/ghttp，范围含请求级时执行）

把 `zz_alloc_investigate_test.go.txt` 复制为两侧 `net/ghttp/zz_alloc_investigate_test.go`（package ghttp，公开 API，可跨版本编译）。

- 负载：24 字段 `allocBigReq`（4 条 v 规则、含 tags 切片）+ 无标签版；6 字段 `cmpSmallReq`（2 条 v 规则）。
- 场景：JSON POST、JSON NoTag、Query GET、Query 重复 key、Form POST（24 字段 `url.Values.Encode()`）、RequestBuildOnly（脚手架对照）。
- 要点：`GetServer(name+guid.S())` 后必须 `s.sessionManager = gsession.New(time.Hour, gsession.NewStorageMemory())`、`SetDumpRouterMap(false)`；handler 入参结构体名以 `Req` 结尾；请求 `httptest.NewRequest` + `s.ServeHTTP`，记录器校验状态码 200（非 200 立即 `b.Fatal`，避免静默测到错误路径）。
- 运行：按 A→B→B→A 顺序交替 4 轮，每轮 `-count 3`，合并取中位数；替换下面的 worktree 侧与输出文件名：

```bash
MSYS_NO_PATHCONV=1 docker run --rm \
  -v "<repo>/.worktree/perf-target:/gf" -v "<bench-out>:/out" \
  -v <gomod-cache>:/go/pkg/mod -v <gocache>:/root/.cache/go-build \
  -w /gf -e TZ=Asia/Shanghai golang:1.25 \
  bash -c 'go test ./net/ghttp/ -run "^$" -bench "BenchmarkAllocInvest|BenchmarkCompare_" -benchtime 20000x -count 3 > /out/ghttp-target-r1.txt 2>&1'
```

### 并发模式（范围含请求级并发时执行）

- 两侧 `net/ghttp/` 已放好 `zz_alloc_investigate_test.go` 的基础上，再把 `zz_parallel_bench_test.go.txt` 复制为 `zz_parallel_bench_test.go`（复用前者的负载、handler 与服务器构造；worker 内状态校验用 `b.Errorf`，`b.Fatal` 不能用于 `RunParallel` 子 goroutine）。
- 运行：同上面的容器命令，`-bench` 过滤 `^BenchmarkParallel_`，加 `-cpu 1,2,4,8,12`（按容器可用核数取到最大值，如 12 线程宿主用这组）测 GOMAXPROCS 扩展；A→B→B→A 交替 4 轮，每轮 `-benchtime 20000x -count 3`。
- 解析：`parse_bench.py` 直接可用（key 带 `-N` 核数后缀，单核输出无后缀）。
- 派生指标：聚合吞吐 = 1e9 ÷ ns/op（该核数下的墙钟摊销）；扩展倍数 = 1 核耗时 ÷ N 核耗时；净额扣同核数下 `BenchmarkParallel_RequestBuildOnly`；每请求 B/op、allocs 不随核数变化。

## 4. 组件级基准（范围含组件级时执行）

- 选包：按第 1 节确认的范围——全包筛选（`git grep -l '^func Benchmark' <ref> -- '*_test.go' ':!contrib/*' ':!cmd/*' ':!examples/*'` 取路径所在包；contrib/cmd/examples 是独立 Go 模块，不在根模块跑）或指定包。常测：gjson、gconv、gstr/gregex、gvalid/gstructs/gmeta、gmap/garray/gset/glist/gvar/gtype/gring/gqueue/gpool、gcache、gtime、gfpool、gtimer、gcron、deepcopy、instance、gi18n、gcfg、gutil、grand、guid、gerror、internal/utils；`net/ghttp` 走第 3 节，`os/grpool`、`encoding/ghash` 不测（见第 5 节）。
- 同步基准文件与编译检查同第 2 节。
- 筛选轮（全包时）：`-p 1 <pkgs> -run '^$' -bench . -benchmem -benchtime 100ms -count 3`，交替 2 轮；抓出 `|CPU|>=5%`、B/op 或 allocs 变化的条目。
- 聚焦轮（筛选轮有变化的包与关键包）：`-benchtime 200ms -count 5`，交替 2 轮。
- 解析：有 Python 环境可直接 `python parse_bench.py --base comp-base-r1.txt comp-base-r2.txt --target comp-target-r1.txt comp-target-r2.txt`（脚本在 skill 目录）；没有 Python 则按第 5 节规则汇总各轮输出（剔除校准样本，CPU 取中位数，B/op、allocs/op 取众数），对比两侧变化。

## 5. 解析与判定

- 每个 benchmark 的样本按“迭代数 N 不低于最大 N 的 1/10”过滤，剔除 Go 校准行（迭代数为 1 且 B/op 很大的首行，一次性初始化污染），再对有效样本取中位数。
- B/op 与 allocs/op 取众数，两侧不同即视为变化。
- CPU 用未改动包（gvar/gtype/glist/gring/gqueue/gpool/guid/gerror 等）估噪声：通常 ±5~10%，并行锁基准（gset/gmap/gcache 的 RunParallel）可到 ±20%，同版本不同轮次方向相反时不下结论。
- 并发（`RunParallel`）条目的 ns/op 是多 worker 墙钟摊销：两侧按同一 `-cpu` 值互比；差异 <10% 仍算噪声；高核数出现持平或反常时，先按第 6 节查 CPU 利用率与锁/GC 归因再下结论。
- 已知伪变化（直接排除，不写进结论）：
  - `encoding/ghash`：基准丢弃返回值且函数可内联，哈希循环被编译器消掉，两版机器码一致；16→4ns 只是循环地址对齐差异（验证：源码 md5 相同 + `go tool objdump` 对比）。
  - `gtimer.PriorityQueue_Pop`：受前序 `Benchmark_Add` 残留队列影响（有样本落在排空后 14ns、0 alloc）。
  - `garray.AnyArray_Add`、`AnySortedArray_Add`：全局数组随迭代无限增长。
  - `os/grpool`：基准手动固定 50 万次异步任务。

## 6. 归因与验证

```bash
git log --first-parent --date=short --format='%ad %h %s' <base>..<target> | grep -E 'perf|#' # 找相关 PR 与日期
git diff <base> <target> -- <pkg> ':!*_test.go'                        # 看实现变更
```

- CPU profile：`-benchtime 100000x -count=1 -cpuprofile /out/x.cpu`；容器内 `go tool pprof -top -cum -nodecount=120 -sample_index=cpu /out/x.cpu`。
- 内存 profile：`-benchtime 20000x -memprofile /out/x.mem`，`-sample_index=alloc_space|alloc_objects`，`-top -cum -unit=KB`。
- 可疑回归做局部 A/B：备份文件 → 临时移除/恢复可疑代码 → 同一基准复测 → 还原并 `git diff --stat` 确认干净（例：gconv 标量转换的 `reflect.Value` 解包断言移除后 `Float_To_Int` 从 14.7 恢复到 13.2ns）。
- GC 次数：`GODEBUG=gctrace=1` 跑固定迭代，统计 `^gc ` 行数。
- 并发归因（并行度异常低、吞吐不随核数扩展时）：
  - CPU 利用率 = cpuprofile 头的 `Total samples ÷ Duration`，远低于核数说明存在等待。
  - 锁/阻塞：`-mutexprofile /out/x.mutex -blockprofile /out/x.block`；`go tool pprof -top -sample_index=contentions /out/x.mutex`（阻塞用默认 delay），`-traces` 看持锁调用栈。
  - 分离 GC 与锁：同一命令加 `GOGC=off` 短跑（如 `-benchtime 3000x`）对照——关 GC 显著变快是 GC/分配速率封顶，仍慢且利用率低则找锁；每操作分配 × 吞吐 ≈ 分配速率，墙钟与每请求分配近似成正比（进程内 12 线程的参考量级约 1.6~2.2GB/s，随机型与核数变化）。
  - `-cpuprofile` 会让绝对耗时虚高（实测同二进制 16.4 vs 22.0µs，约 25%）：正式数据不带 profile，profile 只用于归因。
  - 环境漂移可达 ±40%：只比同一交替窗口内的数据，不跨时段比绝对值。

## 7. 输出与收尾

**给用户的回复**（先结论后数据，不复述过程）：

- 开头一句话结论：基线/目标（ref + commit + 日期）、总体幅度、主要收益、主要代价。
- 请求级表：场景 | 基线 | 目标 | 分配 | allocs | CPU；注明含 `httptest` 脚手架并给出扣脚手架净额，脚手架成本取当次 `BenchmarkAllocInvest_RequestBuildOnly` 实测值（24 字段 JSON POST 的请求构造开销），不照抄历史数字；功能变化（如重复 key 绑定全部值）单独注明。
- 组件级表按组件分组（gjson、gconv、gstr/gregex、gvalid/gstructs/gmeta、实例/配置/定时/时间、gutil/utils/deepcopy、gfpool、容器与其他）；无变化或噪声内的组件一句带过。
- 并发对比（范围含并发时）：最高核数（如 12 线程）吞吐表（场景 | 基线 | 目标 | 吞吐变化，µs/op 与 k ops/s）与 1 核 → N 核扩展倍数；注明聚合吞吐 = 1e9 ÷ ns/op、脚手架净额与瓶颈归因（GC/分配速率或锁）。
- 变化来源：PR 号 + 合并日期 + 对哪项数字有影响；代价/回归清单：项 | 变化幅度 | 来源 PR（写清绝对量）。
- 换算类指标写清口径与公式：单核吞吐 = 1s ÷ 每请求耗时；给定分配速率下的等效吞吐 = 分配速率 ÷ 每请求净分配；GC 为固定请求数内 `gctrace` 计数。
- 表格必须写明单元格顺序与单位（请求级 `分配 / allocs / CPU`，组件级 `耗时 / 分配 / allocs`），首次出现的内部函数名/基准名给一句中文解释，避免裸数字和内部术语。
- 伪变化与不可比项一句话说明；噪声内或方向不一致的数字不写进结论。
- 说明原始数据归档位置（`<TEMP>/gf2-bench/`）。

**对比文档**（开始前已确认要输出文档，或后续用户明确要求时才产出；未确认则只在回复里给结论）：

- 仓库根目录命名 `GoFrame-<范围>性能对比-<目标>-vs-<基线>.md`（年度汇总等名称按用户指定）。
- 对外口径：环境写通用描述（如“Linux 容器，Go 1.25，12 线程”），不写本机路径、脚本名、worktree、本机文档引用、CPU 型号。
- 结构：基线/目标 → 测试方法（含排除项）→ 请求级表与要点 → 并发表（如有）→ 组件级表 → 变化来源 → 代价/回归清单；除用户要求外不写「剩余优化空间/后续建议」等扩展段落。

**收尾**：原始输出、基准文件、脚本存 `<TEMP>/gf2-bench/`；`git worktree remove --force .worktree/perf-base && git worktree remove --force .worktree/perf-target`；`git status` 确认仓内无遗留临时基准文件。
