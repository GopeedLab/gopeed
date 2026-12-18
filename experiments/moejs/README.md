# JavaScript 引擎评估：goja / moejs / Ekuma

目标按顺序判断：**真实扩展先跑通 → 判断 CPU、内存和体积的实际收益 → 再决定是否正式替换。**

最新结果：Ekuma 在 B 站/YouTube 的冷路径 CPU 上节省约 47% / 56%；三个引擎都缓存编译产物后，moejs 在本组扩展中最快。goja 自身缓存 bundle 也能节省约 71% / 73% CPU。内存并非全面改善；继续研究，暂不切换生产。

所有实验在同一个草稿 PR #1672。目录沿用最初 moejs 调研的名称，生产引擎、根 module 依赖和默认构建均不变。

**范围提醒：YouTube 只验证 `onResolve` 元数据，输出仍是原始 watch URL。离线计时使用简化合成响应；Blob mock 不执行生产函数，未跑 WebView/player/PoToken/SABR 媒体准备。它不是从提交链接到媒体流就绪的总耗时。** 具体测试边界和更正见 [BENCHMARKS.md](BENCHMARKS.md#youtube-实际验证到哪一步)。

**新增真实重计算测试：[PLAYER_AST.md](PLAYER_AST.md)**。从播放器准备中单独抽出 AST 解析和签名函数/时间戳提取，四个实际运行环境处理同一份 2.76 MB 的 YouTube `base.js`：goja 约 46.26 秒、moejs 3.98 秒、Ekuma 5.43 秒、原生 WKWebView 0.36 秒，三轮输出完全一致。当前扩展已将此步放在 WebView，不能把它当成仅替换 Go 引擎就能获得的收益；PoToken 本身未在本实验中执行。

- **最新总表与上游 benchmark 审核：[BENCHMARKS.md](BENCHMARKS.md)**。moejs v0.1.1 / Ekuma v0.3.0 / 项目锁定 goja，统一 Go 1.27.4；分别比较冷执行、仅编译、缓存 bundle 后新建环境、已加载环境热执行和两套通用 JS 基准。数据在 [results/benchmark-audit-2026-12-02](results/benchmark-audit-2026-12-02)。
- 第一轮三引擎比较（2026-12-02）：[EKUMA.md](EKUMA.md)，含完整宿主限制与 Intl 对照。该轮 moejs 使用 11 月快照；原始数据在 [results/ekuma-2026-12-02](results/ekuma-2026-12-02)，复现需 checkout `70f07e96`。
- 2026-11-14 历史 moejs 调研：[REPORT.md](REPORT.md)、[RESOURCES.md](RESOURCES.md)。使用 Go 1.26.0，原始结果保留；复现原版需 checkout `9504e33a`，不能将新工具链的数字直接拼入旧表。

## 复现当前版本

从本目录运行，需要 Git、Python 3 和 Go 1.27.4。Ekuma v0.3.0 的 module 最低要求 Go 1.27，仅本实验 module 升级。

```sh
python3 fetch_sources.py
go test -v -timeout 3m
# 可选：访问 Bilibili / YouTube / Twitter 公开接口，不需要账户 Cookie。
GOPEED_MOEJS_LIVE=1 go test -run TestLiveResolve -v -timeout 5m
# 资源测量应单独运行，避免其他构建/测试负载。
python3 measure_resources.py --engines goja moejs ekuma --output-dir results/benchmark-audit-2026-12-02/extensions
GOMAXPROCS=1 GOGC=100 GOMEMLIMIT=off go test -pgo=off -run '^$' -bench BenchmarkCompileBundle -benchmem -benchtime=300ms -count=5 -timeout 4m > results/benchmark-audit-2026-12-02/compile-bench.txt
# 通用 JS 热执行：固定上游源码，校验 SHA-256；与资源测量分开运行。
GOPEED_FETCH_STANDARD=1 go test -run TestFetchStandardBenchmarks -v
python3 measure_standard.py
python3 summarize_audit.py
python3 measure_size.py --output-dir results/benchmark-audit-2026-12-02
```

`fetch_sources.py` 取固定提交的原始 `dist/index.js`，校验已记录的 SHA-256，不执行 npm 安装或构建。下载文件和二进制不入库。来源清单为 [results/sources.json](results/sources.json)。

## 实验范围

- goja 基线调用真实的 `pkg/download/engine.NewEngine`；moejs 使用其 eventloop/webapi 与 Gopeed polyfill/XHR；Ekuma 使用自建调度/元数据 HTTP/URL 适配和 Gopeed polyfill/stream/fetch/XHR JS。
- 三个完整扩展包执行 `onResolve`，比较资源输出和请求路径。回放替换 HTTP 响应，没有替换 SDK 函数。YouTube 的 session/config 固定返回 503，走本地 session fallback，再提供 player JSON。
- Blob、FFmpeg、WebView、task 为模拟宿主。FFmpeg mock 遇到实际合并会报错，WebView 只接受 UA 查询。`onStart/onError` 通过不代表下载、SABR/PoToken、真实任务生命周期已兼容。
- Ekuma 与 moejs 的显式 Request/Resource 拷入拷出经过 `Resource.Validate()`；真实 Go 可变对象和方法仍需完整移植。Ekuma URL/HTTP 的原型限制见最新报告。
- 本地 HTTP server 验证 JSON、定时器和真正的请求取消；三个宿主的取消错误形式不同，测试明确记录差异。
- 资源 worker 比较进程 user+system CPU、峰值 RSS、保留 1/8 个 VM 的稳定存活堆。分别测冷执行、预编译 bundle 后的新环境和已加载环境热执行；热执行的调用表达式也提前编译。驱动支持 `--engines`、`--output-dir`、`--summarize-only`、`--cached-only`；引擎参数默认仍为原来的两个引擎，本轮显式指定三个。
- 体积脚本测独立解释器探针和真实 CLI 的候选引擎共存成本，不伪造完整替换后的安装包。CLI 构建可能临时补充实验 module 依赖，最后执行 tidy。

回放测试不访问外网，但固定扩展 bundle 需事先下载；只有指定 `GOPEED_MOEJS_LIVE=1` 才执行公开网站联网解析。上述限制不影响相同输入的原型对照，但不能据此承诺生产行为完全兼容。
