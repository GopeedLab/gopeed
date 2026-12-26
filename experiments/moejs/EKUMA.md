# Ekuma 与 goja、moejs 的同口径评估

日期：2026-12-02。继续使用草稿 PR #1672，生产默认引擎不变。

> 本文保留第一轮三引擎测量（moejs 11 月 13 日快照）。最新 moejs v0.1.1、严格预编译热执行、新增 bundle 缓存实测和上游 benchmark 审核见 [BENCHMARKS.md](BENCHMARKS.md)。复现本文归档数据需 checkout `70f07e96`；当前代码请使用最新报告的结果目录。

## 判断

**Ekuma 值得进一步验证完整宿主接入，现阶段仍不能直接替换生产 goja。**

与前一轮 moejs 的十几个百分点不同，Ekuma 原型在 B 站、YouTube 冷路径上节省约一半 CPU。只编译扩展包的对照也能复现这项优势，说明收益不只是原型少实现了一部分宿主功能。它不是所有指标都更好：热执行仍是 moejs 更快，YouTube 的存活堆高于 goja；本轮只跑通解析，没有验证真实媒体下载或最终安装包。

## 版本和口径

- Ekuma 固定 [`v0.3.0 / 4a09a317`](https://github.com/hajimehoshi/ekuma/tree/4a09a31725ac01c0df6604c0ebdd3674b9b451f8)，发布于 2026-12-01。它要求 Go 1.27，公开 Go API 仍不稳定。
- goja 与 moejs 沿用原 PR 固定版本；Gopeed 生产源码保持原基线 `be0a3954`，没有混入当前工作目录的其他分支改动。
- **三引擎全部在 Go 1.27.4 上重测**，Apple M1 / 8 GiB / macOS 14.6.1；不拿 11 月 Go 1.26 的数字直接拼表。只升级独立实验 module 的工具链，不升级根 module 或默认构建。
- 使用相同三个固定 bundle、相同 HTTP 回放、相同资源输出校验。来源与 SHA-256 见 [sources.json](results/sources.json)。
- CPU/内存沿用资源 worker：`GOMAXPROCS=1 GOGC=100 GOMEMLIMIT=off`，关闭 PGO；每个样本为独立进程，轮换三个引擎先后顺序，5 次重复取中位数，共 **180 个进程样本**。
- cold 每个样本完成 20 次“新建环境 → 克隆输入 → 编译/加载整个 bundle → 解析 → 关闭”；warm 在已加载环境内解析 200 次。CPU 是进程 user + system 时间，包括测量区间内的自然 GC；末尾人为强制 GC、RSS 采样和 sampler 子进程不在 CPU 计时中。
- 驻留组从未创建引擎的基线开始，分别保留 1 / 8 个环境。等待异步清理及多轮 GC 稳定后，取 Go 存活堆相对基线的增量；源输入和 VM 均显式保活。
- RSS 是同一个三引擎 worker 的进程占用，含公共代码页、测试框架和 allocator 页面，**不等于完整 Gopeed 应用内存**。内存结论使用 `retained` 组，不使用 cold/warm 的基线差值。

## 扩展是否跑通

| 路径 | goja | moejs | Ekuma |
| --- | --- | --- | --- |
| Bilibili 完整发布 bundle，3 分 P / SDK 签名 / 画质选择 | 回放和联网通过 | 回放和联网通过 | 回放和联网通过 |
| YouTube 完整发布 bundle，YouTube.js 元数据解析 | 回放和联网通过 | 回放和联网通过 | 回放和联网通过 |
| Twitter 完整发布 bundle，guest token / GraphQL / 媒体筛选 | 回放和联网通过 | 回放和联网通过 | 回放和联网通过 |
| onStart / onError 回调 | 模拟宿主通过 | 模拟宿主通过 | 模拟宿主通过 |
| 本地异步 HTTP、请求取消、timer / callback 超时 | 通过，保留已知取消错误差异 | 通过 | 通过 |

解析输出逐字比较一致；资源 worker 的输出 SHA-256 在三引擎、各轮及各模式间一致。联网测试不使用 Cookie，输入与前轮相同；不以单次联网耗时宣称速度倍数。

Ekuma 的 `TestEkumaResolveWriteback` 也验证了 Go Request → 显式 map 输入 → JS 解析 → labels 字符串化 → Go Resource，并通过 `Resource.Validate()`。

**仍然模拟 Blob / FFmpeg / WebView 宿主。** WebView 只返回 UA，Blob 只注册模拟 URL，真正 merge 会报错。媒体下载、SABR/PoToken、FFmpeg、暂停/恢复、任务持久化和完整 Go 生命周期都未验证。

证据：[compatibility.txt](results/ekuma-2026-12-02/compatibility.txt)、[live.txt](results/ekuma-2026-12-02/live.txt)。普通测试、`go vet` 和 Ekuma 宿主路径的 [race 检查](results/ekuma-2026-12-02/race.txt) 均通过；timer 回调中的无限 JS 循环也能由 context deadline 中断。

## CPU 和内存

### 每次冷解析的 CPU 时间

| 扩展 | goja (ms) | moejs (ms) | Ekuma (ms) | Ekuma 相对 goja 减少 |
| --- | ---: | ---: | ---: | ---: |
| bilibili | 115.373 | 104.185 | 60.524 | 47.5% |
| youtube | 269.051 | 240.255 | 121.921 | 54.7% |
| twitter | 15.163 | 10.681 | 10.153 | 33.0% |


这些是扩展运行时片段的 CPU：B 站每次约省 55 ms，YouTube 约省 147 ms；没有包含真实网络、媒体下载和 FFmpeg 合并，不能据此承诺整次下载快一倍。

### 连续 20 次冷解析期间的进程峰值 RSS

| 扩展 | goja (MiB) | moejs (MiB) | Ekuma (MiB) |
| --- | ---: | ---: | ---: |
| bilibili | 159.5 | 173.0 | 130.2 |
| youtube | 288.8 | 343.9 | 202.1 |
| twitter | 82.4 | 87.8 | 85.9 |


### 保留完整环境时的存活 Go 堆增量

| 扩展 | 环境数 | goja (MiB) | moejs (MiB) | Ekuma (MiB) |
| --- | ---: | ---: | ---: | ---: |
| bilibili | 1 | 15.98 | 15.66 | 14.88 |
| bilibili | 8 | 126.81 | 120.60 | 114.87 |
| youtube | 1 | 32.60 | 41.22 | 36.05 |
| youtube | 8 | 259.76 | 320.54 | 283.17 |
| twitter | 1 | 2.65 | 2.63 | 3.12 |
| twitter | 8 | 20.18 | 19.47 | 22.04 |


RSS 与存活堆是两种指标。Ekuma 在大 bundle 的进程峰值上更低，但不能因此声称每个 VM 都更省内存。尤其 YouTube 的存活堆高于 goja。

### 已加载环境的每次热解析 CPU

| 扩展 | goja (ms) | moejs (ms) | Ekuma (ms) |
| --- | ---: | ---: | ---: |
| bilibili | 19.967 | 3.318 | 5.589 |
| youtube | 2.938 | 0.228 | 0.756 |
| twitter | 3.340 | 0.478 | 1.021 |


热执行并非 Ekuma 全面领先。当前固定 Gopeed 基线每个扩展事件重建环境，因此 cold 比 warm 更贴近本次替换决策。

原始数据：[resources.json](results/ekuma-2026-12-02/resources.json)、[resources-summary.json](results/ekuma-2026-12-02/resources-summary.json)、[运行日志](results/ekuma-2026-12-02/resources-run.txt)。

## 去掉宿主差异的编译对照

三个引擎直接编译相同 bundle，不初始化 URL、HTTP、事件循环或 Gopeed host，也不执行脚本。goja 使用 `Compile`，moejs 使用 `CompileScript`，Ekuma 使用 `ParseUnboundScript`。每项 300 ms、5 次重复。

| 扩展 | goja (ms) | moejs (ms) | Ekuma (ms) | goja / Ekuma |
| --- | ---: | ---: | ---: | ---: |
| bilibili | 79.539 | 82.104 | 39.348 | 2.02× |
| youtube | 198.327 | 195.110 | 88.156 | 2.25× |
| twitter | 5.123 | 5.044 | 2.831 | 1.81× |


这支持 Ekuma 的冷路径收益确实有编译环节的贡献，但不能把“只编译”的倍数套用到完整下载。另以相同 JS buffered Response 对照热执行，结果见 [bench-summary.json](results/ekuma-2026-12-02/bench-summary.json)。底层 URL/Headers 等仍不同，这不是严格隔离的解释器指令测试。

## 体积

`CGO_ENABLED=0 -trimpath -pgo=off -ldflags='-s -w'`；gzip level 9、mtime 0。每个独立解释器程序可从命令行执行任意 JS，防止 linker 裁掉实际执行功能。

| 目标 | goja (MiB) | moejs (MiB) | Ekuma (MiB) | Ekuma 相对 goja 的 gzip 减少 |
| --- | ---: | ---: | ---: | ---: |
| darwin/arm64 | 9.24 | 8.14 | 7.10 | 621 KiB |
| linux/amd64 | 9.60 | 8.50 | 7.41 | 637 KiB |
| windows/amd64 | 9.81 | 8.73 | 7.57 | 662 KiB |
| android/arm64 | 9.94 | 8.88 | 7.75 | 616 KiB |


在 macOS arm64，同一探针开启可选 Intl 后，Ekuma 从 **7.10 MiB 增至 15.43 MiB**；gzip 从 2.71 MiB 增至 9.66 MiB。


项目锁定的 goja 没有内置 Intl；实测 `typeof Intl` 返回 `undefined`。Ekuma 默认不导入 Intl 时也返回 `undefined`，显式导入 `ekuma/intl` 后返回 `object`，见 [intl-probe.txt](results/ekuma-2026-12-02/intl-probe.txt)。因此上表的 goja / Ekuma 默认体积比较双方均不带 Intl。开启 Ekuma Intl 的额外体积属于新增国际化能力的成本，不计入本次默认替换成本。三个被测扩展的解析不依赖 Intl。

| CLI 目标 | 原生产 goja (MiB) | 再加 moejs/webapi (MiB) | 再加 Ekuma core (MiB) |
| --- | ---: | ---: | ---: |
| darwin/arm64 | 49.20 | 55.48 | 54.95 |
| linux/amd64 | 50.97 | 57.49 | 56.97 |
| windows/amd64 | 52.09 | 58.74 | 58.21 |


CLI 是原生产 goja 程序额外链接候选引擎的过渡成本：moejs 项还包括其 eventloop/webapi，Ekuma 项只有核心引擎，**不包括尚未完成的生产 host**，二者不能作为同能力宿主的最终体积对比。未构建“完全移除 goja 后”的 CLI、c-shared、Flutter installer、APK 或 IPA，不能用独立程序的差额直接推算最终安装包缩小量。Android 仅做独立解释器交叉编译。

证据：[size.json](results/ekuma-2026-12-02/size.json)、[size-build.txt](results/ekuma-2026-12-02/size-build.txt)。

## 接入成本与限制

Ekuma 本身是语言引擎。原型复用了 Gopeed 的 polyfill、stream、fetch、XHR JS，并新增 单一 goroutine 上的 timer / Promise 完成调度、Go HTTP 元数据传输及 HTTP URL 适配。解析和异步取消测试已通过，但这部分仍是实验代码：

- URL 适配基于 Go `net/url`，仅验证所用 HTTP URL/查询参数路径；没有宣称 WHATWG URL 完整兼容。现有 goja_nodejs URL 的 host/searchParams 修改行为与该适配存在已记录差异。
- 原型 HTTP 完整缓冲响应，限制 16 MiB，只支持所测文本/二进制请求体；没有实现生产代理、Cookie jar、TLS fingerprint、FormData 或流式 backpressure。不能把它用于真实媒体传输。
- Ekuma Go API 类似 `syscall/js`：`ValueOf` 的 map 是复制，Go struct 指针不自动映射，真实 Request/Task/Storage/File 等对象和方法仍需显式包装。JS 修改 Go map 的写回没有自动保留。
- Blob opener、FFmpeg WASM、WebView 回调与函数序列化、session 保活、事件超时和 pending promise 的完整行为都需移植并运行现有测试。
- Go 1.27 是引入依赖的实际前提；本次只确认实验与 CLI 交叉构建，未验证移动端 FFI / iOS 全链路。可选 Intl 在 iOS 上的额外构建要求也需单独验证。

上游固定版 [README/API](https://github.com/hajimehoshi/ekuma/blob/4a09a31725ac01c0df6604c0ebdd3674b9b451f8/README.md)、[vm.go](https://github.com/hajimehoshi/ekuma/blob/4a09a31725ac01c0df6604c0ebdd3674b9b451f8/vm.go)、[许可证](https://github.com/hajimehoshi/ekuma/blob/4a09a31725ac01c0df6604c0ebdd3674b9b451f8/LICENSE) 是 API、工具链与分发声明的依据。0BSD 代码及 Unicode/可选 Intl 数据表的 notices 需随相应构建保留。

## 下一步建议

继续保留草稿，不切换默认引擎。Ekuma 的冷 CPU 结果足以支持一次有边界的完整下载 PoC，优先验证 B 站和 YouTube 的真实 Blob/FFmpeg/WebView 路径、取消/恢复和 Go 对象写回；通过后再衡量完整产品的 CPU、峰值/常驻内存和安装包。moejs 沿用前轮结论，暂没有同等强的冷路径迁移理由。

## 复现

从本目录使用 Go 1.27.4：

```sh
python3 fetch_sources.py
go test -v -timeout 3m
GOPEED_MOEJS_LIVE=1 go test -run TestLiveResolve -v -timeout 5m
python3 measure_resources.py --engines goja moejs ekuma --output-dir results/ekuma-2026-12-02
GOMAXPROCS=1 go test -pgo=off -run '^$' -bench 'BenchmarkBufferedTransport|BenchmarkBareRuntime' -benchmem -benchtime=500ms -count=5
GOMAXPROCS=1 go test -pgo=off -run '^$' -bench BenchmarkCompileBundle -benchmem -benchtime=300ms -count=5
python3 measure_size.py --output-dir results/ekuma-2026-12-02
```

CPU 测量应单独执行，避免与构建或联网测试并发。11 月的历史数据仍保留在原位置，复现旧工具链需 checkout `9504e33a`，不能拿当前 Go 1.27 的执行结果覆盖旧结论。
