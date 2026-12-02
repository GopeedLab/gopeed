# JavaScript 引擎评估：goja / moejs / Ekuma

目标按顺序判断：**真实扩展先跑通 → 判断 CPU、内存和体积的实际收益 → 再决定是否正式替换。**

最新结果：Ekuma 在 B 站/YouTube 的冷路径 CPU 上节省约 48% / 55%，内存并非全面改善；值得继续验证完整接入，暂不切换生产。

所有实验在同一个草稿 PR #1672。目录沿用最初 moejs 调研的名称，生产引擎、根 module 依赖和默认构建均不变。

- **最新三引擎比较（2026-12-02）：[EKUMA.md](EKUMA.md)**。Ekuma v0.3.0，三个引擎统一使用 Go 1.27.4；数据在 [results/ekuma-2026-12-02](results/ekuma-2026-12-02)。
- 2026-11-14 历史 moejs 调研：[REPORT.md](REPORT.md)、[RESOURCES.md](RESOURCES.md)。使用 Go 1.26.0，原始结果保留；复现原版需 checkout `9504e33a`，不能将新工具链的数字直接拼入旧表。

## 复现当前版本

从本目录运行，需要 Git、Python 3 和 Go 1.27.4。Ekuma v0.3.0 的 module 最低要求 Go 1.27，仅本实验 module 升级。

```sh
python3 fetch_sources.py
go test -v -timeout 3m
# 可选：访问 Bilibili / YouTube / Twitter 公开接口，不需要账户 Cookie。
GOPEED_MOEJS_LIVE=1 go test -run TestLiveResolve -v -timeout 5m
# 资源测量应单独运行，避免其他构建/测试负载。
python3 measure_resources.py --engines goja moejs ekuma --output-dir results/ekuma-2026-12-02
# 热执行和空 VM 对照；仅编译扩展包的对照另用 300ms。
GOMAXPROCS=1 go test -pgo=off -run '^$' -bench 'BenchmarkBufferedTransport|BenchmarkBareRuntime' -benchmem -benchtime=500ms -count=5 > results/ekuma-2026-12-02/bench.txt
GOMAXPROCS=1 go test -pgo=off -run '^$' -bench BenchmarkCompileBundle -benchmem -benchtime=300ms -count=5 >> results/ekuma-2026-12-02/bench.txt
python3 summarize.py --results-dir results/ekuma-2026-12-02
python3 measure_size.py --output-dir results/ekuma-2026-12-02
```

`fetch_sources.py` 取固定提交的原始 `dist/index.js`，校验已记录的 SHA-256，不执行 npm 安装或构建。下载文件和二进制不入库。来源清单为 [results/sources.json](results/sources.json)。

## 实验范围

- goja 基线调用真实的 `pkg/download/engine.NewEngine`；moejs 使用其 eventloop/webapi 与 Gopeed polyfill/XHR；Ekuma 使用自建调度/元数据 HTTP/URL 适配和 Gopeed polyfill/stream/fetch/XHR JS。
- 三个完整扩展包执行 `onResolve`，比较资源输出和请求路径。回放替换 HTTP 响应，没有替换 SDK 函数。YouTube 的 session/config 固定返回 503，走本地 session fallback，再提供 player JSON。
- Blob、FFmpeg、WebView、task 为模拟宿主。FFmpeg mock 遇到实际合并会报错，WebView 只接受 UA 查询。`onStart/onError` 通过不代表下载、SABR/PoToken、真实任务生命周期已兼容。
- Ekuma 与 moejs 的显式 Request/Resource 拷入拷出经过 `Resource.Validate()`；真实 Go 可变对象和方法仍需完整移植。Ekuma URL/HTTP 的原型限制见最新报告。
- 本地 HTTP server 验证 JSON、定时器和真正的请求取消；三个宿主的取消错误形式不同，测试明确记录差异。
- 资源 worker 比较进程 user+system CPU、峰值 RSS、保留 1/8 个 VM 的稳定存活堆。驱动支持 `--engines`、`--output-dir`、`--summarize-only`；默认仍为旧的两个引擎，避免破坏已有复现命令。
- 体积脚本测独立解释器探针和真实 CLI 的候选引擎共存成本，不伪造完整替换后的安装包。CLI 构建可能临时补充实验 module 依赖，最后执行 tidy。

回放测试不访问外网，但固定扩展 bundle 需事先下载；只有指定 `GOPEED_MOEJS_LIVE=1` 才执行公开网站联网解析。上述限制不影响相同输入的原型对照，但不能据此承诺生产行为完全兼容。
