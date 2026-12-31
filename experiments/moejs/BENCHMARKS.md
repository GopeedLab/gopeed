# 三引擎冷执行、编译缓存与热执行总对照

2026-12-02；同一个草稿 PR #1672。**当前每次编译的扩展事件路径，Ekuma 最快；缓存 bundle 后，这三个扩展的对照由 moejs 领先。goja 自身的编译缓存收益也很大。** 这些是元数据解析原型的 CPU 结果，尚不能据此批准生产替换。

> **计时范围更正：这些秒数不是用户从提交 YouTube 链接到可以开始媒体传输的总等待时间。** 此处只计 `onResolve`，离线输入还是简化的合成 HTTP 响应。完整 bundle 被加载，不等于其完整下载准备流程已经执行。此前聊天将这组数据称为“扩展解析总耗时”容易造成误解，应以本段限定为准。

> **后续已补测真实播放器 AST 重计算**：见 [PLAYER_AST.md](PLAYER_AST.md)。这段此前未计入的真实算法，goja 46.26 秒 / moejs 3.98 秒 / Ekuma 5.43 秒 / 原生 WebView 0.36 秒；当前扩展已在 WebView 内执行它。下表仍仅是较轻的元数据阶段，不能代替该项或完整下载准备。

## YouTube 实际验证到哪一步

- 单视频 `onResolve` 使用 `withPlayer:false` 初始化 YouTube.js，调用 `getBasicInfo` 读取标题，再生成文件名和任务 labels。返回的 `req.url` 仍是原始 `youtube.com/watch` 页面地址；并不是最终可读取的媒体流。
- 离线响应是 `replay.js` 手写的最小数据：session/config 固定 503 走本地 fallback，player 响应的 `adaptiveFormats` 为空。没有真实网络等待，也没有覆盖真实播放器脚本、格式列表、复杂响应或反爬流程的成本。0.276 / 0.240 / 0.122 秒只是该简化输入下的新环境元数据阶段。
- `onStart` 注册 Blob 生产函数，真正执行该函数后才会进入后续 WebView/player/PoToken/SABR 流准备和 FFmpeg 输入流程。实验 Blob mock 直接返回 `blob:replay/...`，不调用传入的生产函数；因此 lifecycle 测试通过只表示外层回调/注册行为通过，不表示上述工作已执行。
- 联网检查确实访问公开接口，但也只检查同一个元数据 `onResolve`，宿主仍被模拟。归档日志中 YouTube 的单次已加载调用为 goja 2.55 秒、moejs 1.01 秒、Ekuma 0.60 秒；它们顺序执行、各一次、未控制连接/DNS/TLS 等预热，不是引擎速度对比，也不包含此前环境创建/编译，不能作为用户完整等待时间。

因此，这些实验可以比较固定简化输入下的环境创建、编译和元数据处理成本；**尚未验证更换引擎能让用户实际 YouTube 下载准备快多少秒**。该问题需要真实宿主执行到媒体流就绪或首批媒体字节，并分别记录网络、WebView/令牌、JS、流准备各阶段，不能从现有表格推算。

## 先澄清“编译之后执行”

之前的“B 站/YouTube 只有十几个百分点收益”对应 **moejs 的完整冷流程**。如果理解成“代码编译好了以后，执行本身也只快十几个百分点”，这个说法不成立。本轮把下面四种操作分别测量，不再统称“编译执行”：

1. **冷执行**：新建环境、初始化宿主、编译并加载整个扩展 bundle、解析一次、关闭。这里冷的是每个事件的环境；进程本身已启动，全局一次性初始化预热一次后才计时，不包含操作系统启动程序、真实网络和磁盘读取。
2. **仅编译**：直接把相同 bundle 编译成可执行产物，不创建宿主、不执行 bundle，用于核查编译器成本。
3. **缓存编译产物＋新环境**：提前编译一次 bundle，每次仍创建环境、初始化宿主、绑定并执行 bundle、解析一次、关闭。只缓存 bundle，宿主脚本和小调用仍按原路径加载，不复用 JS 全局状态。此项为本轮新增实测，不用“冷耗时减编译耗时”估算。
4. **已加载环境热执行**：环境、bundle 和调用表达式均提前编译/初始化，反复解析。计时中没有 JS 源码编译；仍包含异步调度、SDK 逻辑、宿主调用、结果转换和输出校验。它允许 SDK 复用环境内状态，与只缓存编译产物不同。

固定 Gopeed 基线的 [`doTrigger`](../../pkg/download/extension.go) 每次事件调用 `newExtensionEngine` 并加载扩展；当前未应用通用 bundle 编译缓存，也没有这样复用已加载环境。评估直接换引擎，应先看冷执行；评估架构调整，应看第三、四项。

## 版本和测量方法

| 项目 | 本轮固定值 |
| --- | --- |
| goja | 项目锁定 `v0.0.0-20260106131823-651366fbe6e3`，没有为了跑分替换成新版本 |
| moejs | 升级到稳定版 `v0.1.1`，提交 `b7f49c1f7e502a593d65d4cd9ae3a0b2c3bda070` |
| Ekuma | 稳定版 `v0.3.0`，提交 `4a09a31725ac01c0df6604c0ebdd3674b9b451f8` |
| 环境 | Apple M1 / 8 GiB / macOS 14.6.1 / Go 1.27.4 |
| Go 配置 | `GOMAXPROCS=1 GOGC=100 GOMEMLIMIT=off`，`-pgo=off` |
| 扩展 | 与前轮相同的原始发布 bundle，提交及 SHA-256 见 [sources.json](results/sources.json) |
| 扩展 CPU/内存 | 独立进程，轮换引擎顺序，5 次重复取中位数；冷/缓存每进程 20 次，热执行 200 次，驻留 1/8 VM，共 225 个样本 |
| 仅编译 | 每组目标 300 ms，5 次重复，报告墙钟耗时中位数 |
| 通用 JS | V8 v7 10 项、QuickJS microbench 74 项，各引擎/案例单独进程，轮换顺序，3 轮，共 756 次运行 |

CPU 是同等任务的进程 user + system 时间，包含自然 GC；不是瞬时 CPU 百分比。末尾人为 GC、RSS 采样和采样子进程均不计入 CPU 时间。表内只在同一行比较；编译墙钟耗时与流程 CPU 不做精确减法。

**版本更新边界**：前轮 [EKUMA.md](EKUMA.md) 的 moejs 是 11 月 13 日快照。本轮升级至 v0.1.1，并将热执行的小调用也预编译，所有三引擎扩展数据重新测量。旧结果仍保留，不能拼接成同一版本的表。

## 总对照表

毫秒行是每次操作的耗时；最后两行是通用 JS 热执行的几何平均相对耗时，Ekuma=1，越低越好。`×` 表示 goja 耗时 / 最快者耗时。

<!-- BEGIN comparison -->
| 场景 | 阶段 / 指标（越低越好） | goja | moejs v0.1.1 | Ekuma v0.3.0 | 最快者相对 goja |
| --- | --- | ---: | ---: | ---: | --- |
| B 站 | 冷执行：新环境＋编译加载＋解析，CPU ms/次 | 116.885 | 105.198 | 61.725 | Ekuma，1.89× |
| YouTube | 冷执行：新环境＋编译加载＋解析，CPU ms/次 | 275.612 | 240.248 | 121.881 | Ekuma，2.26× |
| Twitter | 冷执行：新环境＋编译加载＋解析，CPU ms/次 | 15.375 | 10.827 | 9.905 | Ekuma，1.55× |
| B 站 | 仅编译 bundle，墙钟 ms/次 | 81.876 | 82.465 | 39.076 | Ekuma，2.10× |
| YouTube | 仅编译 bundle，墙钟 ms/次 | 203.670 | 195.327 | 85.442 | Ekuma，2.38× |
| Twitter | 仅编译 bundle，墙钟 ms/次 | 5.126 | 4.959 | 2.768 | Ekuma，1.85× |
| B 站 | 缓存 bundle 编译产物＋新环境，CPU ms/次 | 33.666 | 12.306 | 21.603 | moejs，2.74× |
| YouTube | 缓存 bundle 编译产物＋新环境，CPU ms/次 | 75.022 | 20.427 | 32.436 | moejs，3.67× |
| Twitter | 缓存 bundle 编译产物＋新环境，CPU ms/次 | 9.704 | 5.098 | 7.140 | moejs，1.90× |
| B 站 | 复用已加载环境＋预编译调用，CPU ms/次 | 20.239 | 3.308 | 5.604 | moejs，6.12× |
| YouTube | 复用已加载环境＋预编译调用，CPU ms/次 | 2.947 | 0.221 | 0.755 | moejs，13.34× |
| Twitter | 复用已加载环境＋预编译调用，CPU ms/次 | 3.380 | 0.468 | 1.073 | moejs，7.23× |
| V8 v7，10 项 | 通用 JS 热执行，相对耗时指数 | 10.42 | 1.39 | 1.00 | Ekuma，10.42× |
| QuickJS microbench，共同通过的 73/74 项 | 通用 JS 热执行，相对耗时指数 | 12.62 | 2.18 | 1.00 | Ekuma，12.62× |
<!-- END comparison -->

这组数据给出三个不同的事实：

- **直接替换当前事件路径**：Ekuma 的 B 站/YouTube 冷 CPU 约减少 47% / 56%，Twitter 约减少 36%。moejs 的 B 站/YouTube 分别约减少 10% / 13%，此前“收益不够大”的判断仅针对这个路径。
- **编译缓存值得独立研究**：goja 自己缓存 bundle，B 站/YouTube CPU 就约减少 71% / 73%。不能把这项架构收益全部归因于新引擎。三个引擎都缓存后，moejs 在本组扩展中比缓存后的 goja 快约 1.9–3.7 倍，比 Ekuma 快约 1.4–1.8 倍。
- **热执行有数倍提升**：相同已加载环境内，moejs 相对 goja 约 6–13 倍，Ekuma 约 3–4 倍。但 YouTube 热解析的绝对差距只有约 2–3 ms，不能推导整个下载快数倍。大 bundle 首次加载主要受编译/初始化影响，通用计算的赢家也不一定是复杂 SDK/宿主调用的赢家。

证据：[CPU/内存原始样本](results/benchmark-audit-2026-12-02/extensions/resources.json)、[汇总](results/benchmark-audit-2026-12-02/extensions/resources-summary.json)、[编译原始结果](results/benchmark-audit-2026-12-02/compile-bench.txt)、[总表生成脚本](summarize_audit.py)。225 个样本的同一扩展输出 SHA-256 一致。

## Ekuma 和 moejs 的官方 benchmark 谁更快

**Ekuma 有公开 benchmark，而且已经包含 moejs v0.1.1 的直接对比。**

| 来源和场景 | goja 相对耗时 | moejs 相对耗时 | Ekuma 相对耗时 | 覆盖 / 备注 |
| --- | ---: | ---: | ---: | --- |
| Ekuma 官方 V8 v7 | 10.7 | 1.35 | 1.00 | 作者发布的 M3 Pro 单轮结果 |
| Ekuma 官方 QuickJS microbench | 11.3 | 2.34 | 1.00 | 作者发布的 M3 Pro 单轮结果 |
| 本 PR 独立重跑 V8 v7 | 10.42 | 1.39 | 1.00 | M1，3 轮，三引擎全部通过 10/10 |
| 本 PR 独立重跑 microbench | 12.62 | 2.18 | 1.00 | 三方共同通过的 73/74 项 |
| 本 PR microbench，只比较 moejs / Ekuma | — | 2.17 | 1.00 | 两者均通过全部 74 项，不丢弃第 74 项 |

官方数据来源：[Ekuma v0.3.0 的比较说明](https://github.com/hajimehoshi/ekuma/blob/4a09a31725ac01c0df6604c0ebdd3674b9b451f8/_bench/README.md)、[逐项结果](https://github.com/hajimehoshi/ekuma/blob/4a09a31725ac01c0df6604c0ebdd3674b9b451f8/_bench/RESULTS.md)。官方记录使用 Go 1.27.4、新于项目的 goja、发布前的 Ekuma 提交，只跑一轮；它不是中立第三方证明。本 PR 固定相同套件源码，沿用公开的案例选择与计时方式，使用自己的三轮测量，不直接复制官方成绩。

通用套件在计时前创建 VM、编译程序并完成 setup；每个计时批次只编译一个极短的迭代驱动，再在 JS 内循环 b.N 次。这一点与上游方法一致，但不同于 Gopeed bundle 冷加载。每个案例每轮有 1 GiB RSS 上限与超时，失败项保留原始记录。756 次运行中 753 次成功；唯一失败案例是项目旧 goja 缺失 `Date.prototype.toGMTString` 导致的 `date_parse`，三轮均失败。未为跑分补 polyfill；因此三方汇总采用共同 73 项，另保留 moejs/Ekuma 全 74 项对照。

这两个通用套件支持 **Ekuma 综合快于 moejs**；这三个实际扩展的预编译/热调用则由 **moejs 领先**。不是每个 microbench 都由 Ekuma 获胜，不能把套件几何均值理解成任意 JS 都有相同倍数。逐项成绩、失败与原始输出见 [standard-summary.json](results/benchmark-audit-2026-12-02/standard-summary.json)、[standard.json](results/benchmark-audit-2026-12-02/standard.json)、[standard-raw.txt](results/benchmark-audit-2026-12-02/standard-raw.txt)。

## moejs 的 benchmark 有没有“水分”

**目前没有证据说明造假；可复现的热执行优势是真实的，不能把它当成冷加载或完整下载的承诺。** 本 PR 的通用套件也复现了 moejs 显著领先项目 goja 的结果。

审核 [moejs v0.1.1 性能说明](https://github.com/MoeForge/moejs/blob/v0.1.1/docs/performance.md) 和 [V8 race 方法](https://github.com/MoeForge/moejs/blob/v0.1.1/bench/race/README.md) 后，可见其数字有明确的范围：

- 官方 new-api 插件负载是编译一次、复用每个 worker 的 runtime、反复传参和调用。包含参数/结果转换，但不在每次事件中重新编译整个大型扩展。它针对插件调用的热路径。
- V8 官方 score 为 moejs 1429 / goja 163，约 8.8 倍；演示的固定迭代 relay 为 14.289 s / 142.343 s，约 10 倍。relay 的解析发生在计时前，setup/teardown 留在计时内。它使用 8 个组合程序，我们沿用 Ekuma 的 10 个子案例，不能逐字对齐总分。两种方法均公开，也均不同于冷编译。
- 对应 V8 构建脚本固定 Go 1.27.2、CGO=0，moejs 用 `purego`；没有显式启用 PGO，相关 main 目录也没有 `default.pgo`。不能无依据把性能差异归咎于“只有 moejs 开 PGO”。本 PR 全部引擎显式关闭 PGO。
- 默认共享 frozen builtins 的空 VM 优势不能直接套到本项目。Gopeed 允许修改 builtin，本 PR 的扩展及通用套件均用 `MutableIntrinsics:true`。官方说明也披露了 mutable runtime 的额外成本。

**问题在测量范围和负载是否适用。** 只看上游某个大倍数就判断“Gopeed 换完也快十倍”不成立；本轮的冷流程、编译缓存和热执行恰好展示了原因。

## 内存与体积复核

下表为 v0.1.1 同轮资源数据，MiB；存活堆是保留一个完整环境、稳定 GC 后相对无环境基线的增量。峰值 RSS 来自每进程连续 20 次冷执行，包含公共测试程序、代码页和 allocator 页面，不等于完整 Gopeed 应用占用。

| 扩展 / 指标 | goja | moejs | Ekuma |
| --- | ---: | ---: | ---: |
| B 站，1 VM 存活堆增量 | 15.98 | 15.66 | 14.88 |
| YouTube，1 VM 存活堆增量 | 32.60 | 41.22 | 36.05 |
| Twitter，1 VM 存活堆增量 | 2.65 | 2.63 | 3.12 |
| B 站，冷执行进程峰值 RSS | 155.5 | 179.2 | 136.7 |
| YouTube，冷执行进程峰值 RSS | 285.9 | 351.6 | 210.8 |
| Twitter，冷执行进程峰值 RSS | 81.8 | 84.0 | 86.0 |

**内存没有全面获胜者**：Ekuma 大 bundle 冷执行峰值较低，但 YouTube/Twitter 的 VM 存活堆都高于 goja。另检查了 moejs 官方建议的 `ReleaseCallData`：本组 workload 完成后调用只释放约 19–26 KiB，不能解释上述 MiB 级差异；见 [scratch-probe.txt](results/benchmark-audit-2026-12-02/scratch-probe.txt)。实验适配器没有自动释放该 scratch，未将它伪装成完整生产接入。

独立解释器探针、可选 Intl 和真实 CLI 共存构建也以本轮版本重新测量，22 项构建均通过，见 [size.json](results/benchmark-audit-2026-12-02/size.json)。本机 darwin/arm64 的结果如下，MiB：

| 体积指标 | goja | moejs v0.1.1 | Ekuma v0.3.0 |
| --- | ---: | ---: | ---: |
| 独立解释器，strip 后 | 9.24 | 7.84 | 7.10 |
| 独立解释器，gzip 后 | 3.32 | 3.17 | 2.71 |

它们评估引擎和过渡链接成本；完整移除 goja 的宿主移植及安装包尚未完成。压缩后的探针差额为 moejs 约 149 KiB、Ekuma 约 621 KiB，不能直接推算 Flutter 安装包。goja 与 Ekuma core 均不含 Intl，Ekuma 的可选 Intl 属于新增能力，不能作为原有 goja 能力的替换负担。

## 决策

1. **维持同一个草稿 PR，暂不切生产引擎。** 三个完整发布 bundle 的元数据解析已跑通，不代表 Blob/FFmpeg/WebView、真实媒体下载、SABR/PoToken、取消恢复和 Go 可变对象生命周期已完成移植。完整限制见 [EKUMA.md](EKUMA.md)。
2. **当前架构下，Ekuma 值得继续做完整宿主 PoC。** 冷 CPU 节省约一半，已经超过“只有十几个百分点”；但内存/体积不是全面改善，不能单凭这项收益认定值得正式切换。
3. **把 bundle 编译缓存作为独立候选方案。** 本轮 goja 自身的缓存收益足够大，且不需要替换语言引擎。仍需设计缓存键、失效、并发复用和内存上限，不能把此处测试 closure 当成生产实现。
4. **若将来采用编译缓存或持久环境，应重新衡量 moejs。** 它在本组真实扩展的缓存/热路径里领先 Ekuma；通用计算套件的综合排名不能代替实际扩展结果。

## 复现与验证

从本目录执行；CPU 测量保持单独运行，不与编译、联网或 race 检查并发：

```sh
python3 fetch_sources.py
GOPEED_FETCH_STANDARD=1 go test -run TestFetchStandardBenchmarks -v
go test -v -timeout 3m
go vet ./...
go test -race -run 'TestCachedBundle|TestPreparedExtensions' -count=1 -timeout 3m
GOPEED_MOEJS_LIVE=1 go test -run TestLiveResolve -v -count=1 -timeout 5m
python3 measure_resources.py --engines goja moejs ekuma --output-dir results/benchmark-audit-2026-12-02/extensions
GOMAXPROCS=1 GOGC=100 GOMEMLIMIT=off go test -pgo=off -run '^$' -bench BenchmarkCompileBundle -benchmem -benchtime=300ms -count=5 -timeout 4m > results/benchmark-audit-2026-12-02/compile-bench.txt
python3 measure_standard.py
python3 measure_standard.py --report-only
python3 summarize_audit.py
python3 measure_size.py --output-dir results/benchmark-audit-2026-12-02
GOPEED_SCRATCH_PROBE=1 go test -run '^TestMoeScratchProbe$' -v -count=1
```

固定套件下载带 SHA-256 校验；不在 repo 分发上游 JS。通用基准辅助代码保留 0BSD 声明，来源见 [UPSTREAM.md](internal/benchfixtures/UPSTREAM.md)。

功能、缓存与预编译输出校验、vet、针对新增缓存/预编译路径的 race、公开网站解析记录均在 [本轮结果目录](results/benchmark-audit-2026-12-02)。生产代码、根 module、默认构建不变。
