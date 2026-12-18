# 单独实测 YouTube 播放器 AST 解析与变量提取

2026-12-02，继续放在草稿 PR #1672；生产引擎不变。

**用户指出的耗时步骤确实存在，之前的元数据 `onResolve` 测试没有覆盖它。** 这一步不是 PoToken 本身，而是 YouTube.js 下载播放器 `base.js` 后，用 Meriyah 构建 AST，再分析依赖、提取签名解密函数与签名时间戳。现在已将真实算法从下载流程中抽出，在三个 Go 引擎和 Gopeed 原生 WKWebView 上处理同一份真实播放器源码。

## 测的是原来的哪段代码

固定扩展提交 `eeb78d168e053e9a2aad1dbaa309fc11f6992f7c` 的依赖为 YouTube.js 18.0.0、Meriyah 7.3.3、`@ungap/structured-clone` 1.4.0。沿用该扩展锁文件与 Babel 配置，直接导入库实现，没有自己重写解析或提取算法。

YouTube.js `Player.create` 实际使用的流程为：

```js
const analyzer = new JsAnalyzer(playerSource, {
  extractions: [
    { friendlyName: 'nsigFunction', match: nsigMatcher },
    { friendlyName: 'signatureTimestampVar', match: timestampMatcher, collectDependencies: false },
  ],
});
const result = new JsExtractor(analyzer).buildScript({
  disallowSideEffectInitializers: true,
  exportRawValues: true,
  rawValueOnly: ['signatureTimestampVar'],
});
```

本实验的 [player_ast_entry.js](player_ast_entry.js) 调用相同类、matcher 和选项，仅通过子类在 `analyzeAst` 入口/出口插入计时，不替换算法。无浏览器 API 的 Go 引擎按扩展原有策略补 `structuredClone`；WKWebView 使用原生实现。因此这是实际运行环境的对照，包含 API 实现差异，不是只比较解释器指令。

本轮实测 moejs 本身提供 `structuredClone`；goja/Ekuma 使用扩展原有的 JS polyfill，WKWebView 使用浏览器原生实现。这是这段 AST 任务的实际能力差异之一，不能把所有倍数都解释成纯 JS 指令执行速度。

输入来自真实 YouTube `/iframe_api` 指示的播放器：

- Player ID：`e7620c75`；`base.js` **2,755,659 字节**。
- URL：`https://www.youtube.com/s/player/e7620c75/player_es6.vflset/en_US/base.js`。
- SHA-256：`d72048e77889067b8badf9ed22c48198536acb5222c0f02973ad322da9f57bbc`。
- 所有引擎读取这份相同文件；测试中不再联网，不使用简化 player JSON，不是合成 JS 微基准。原始源码不入库，下载脚本必须校验哈希，不允许静默更换输入。

## 耗时，全部使用秒

三轮独立进程、轮换顺序，取中位数。Go 1.27.4 / M1 / 8 GiB / macOS 14.6.1；三个 Go 引擎 `GOMAXPROCS=1 GOGC=100 GOMEMLIMIT=off`，PGO 关闭，mutable builtins。WKWebView 是真实 Gopeed native provider，使用其 JavaScriptCore 和浏览器原生 API，不是 mock，也不是 Node/V8 代替 WebView。

goja 固定项目版本 `v0.0.0-20260106131823-651366fbe6e3`，候选固定 moejs v0.1.1 / Ekuma v0.3.0；不改变生产依赖。

<!-- BEGIN player-table -->
| 阶段，单位：秒 | goja | moejs v0.1.1 | Ekuma v0.3.0 | 原生 WKWebView |
| --- | ---: | ---: | ---: | ---: |
| 构建 AST | 20.324 | 2.148 | 2.651 | 0.187 |
| 分析依赖及匹配目标 | 26.311 | 1.842 | 2.759 | 0.169 |
| 生成提取代码 | 0.110 | 0.004 | 0.004 | 0.005 |
| AST 与提取总耗时 | 46.262 | 3.983 | 5.428 | 0.361 |
| 工具库及环境准备 | 0.041 | 0.033 | 0.020 | 0.849 |
| 环境准备＋AST | 46.303 | 4.015 | 5.449 | 1.220 |
<!-- END player-table -->

主项“AST 与提取总耗时”从调用已加载的提取函数开始，到拿到提取结果结束。库编译、输入注入在前，另列环境准备；网络下载不在计时里。构建 AST、分析依赖、生成输出在 JS 内计时，外层总耗时还包含调用/结果交付。独立取中位数的分项不保证精确相加等于总项。

“环境准备＋AST”包含本测试的 VM/空白 WebView 创建、工具库与输入加载、提取；**不包括导航 YouTube、真实网络、PoToken、SABR 和媒体流就绪**，仍不是完整下载准备时间。WebView 开新进程/窗口的准备时间也会随系统和 profile 状态变化。

## 如何验证没有少算或算错

- 每次均要求找到 `nsigFunction`、有效 `signatureTimestampVar` 和非空生成代码；只解析 AST 而未找到目标不算成功。
- 提取结果：签名时间戳 `20786`，生成代码 **180,371 字节**；所有引擎所有轮次的 SHA-256 均为 `9b6059e0196988e1e0d7c3a914dbb382c01ea7414576647d949476800b940cc9`。
- 另运行未改写的 YouTube.js `Player.create`，仅把 fetch 输入固定到相同真实文件，其输出大小、时间戳、导出列表和哈希也完全相同。该 Node 执行仅为正确性参照，没有充当 WebView 性能数字。
- 三个 Go 引擎每次运行有 180 秒测试超时、185 秒外部看门狗和 2 GiB RSS 上限。失败会保留原始日志，不用较小输入代替或当成零秒。WebView 的 WebContent 在其他进程，不把 Go 包装进程的 CPU/RSS 冒充浏览器 CPU/内存。

本轮共 12 组执行全部成功，没有触发超时/RSS 上限。AST 总耗时范围分别为 goja 45.36–49.43 秒、moejs 3.977–4.028 秒、Ekuma 5.399–5.442 秒、WKWebView 0.353–0.370 秒。三个 Go 引擎处理该真实任务的资源中位数如下；峰值 RSS 是独立测试进程，不是完整 Gopeed：

| 资源指标 | goja | moejs | Ekuma |
| --- | ---: | ---: | ---: |
| 进程 CPU，秒 | 43.26 | 3.98 | 5.43 |
| 进程峰值 RSS，MiB | 1491.5 | 676.0 | 873.9 |

源清单与包版本：[sources.json](results/player-ast-2026-12-02/sources.json)；直接 `Player.create` 参照：[player-create-reference.json](results/player-ast-2026-12-02/player-create-reference.json)；原始数据与逐轮日志：[结果目录](results/player-ast-2026-12-02)。

## 对换引擎的实际含义

这次应该用 AST 大任务的实测解释之前用户遇到的长等待，不能再用几毫秒的标题解析代替这段工作。

但当前扩展已把这段工作交给 WebView：`onResolve` / `prepareSabrStreams` 使用 `withPlayer:false`，随后 WebView 中 `GopeedBgutils.prepare` 执行 `Player.create(undefined)`，把提取后的 `player.data` 传回 Go 引擎。Go 侧用 `Player.fromSource` 恢复对象，不重复构建 AST。历史迁移提交为 [`887e08d`](https://github.com/monkeyWie/gopeed-extension-youtube/commit/887e08d4de9ca4f5940ed94f0bb408573685a5d1)，其目的也明确提到降低内存。

**因此，纯 Go 引擎在这段算法上的提升，不等于当前 Gopeed 更换引擎后的同等收益；当前重计算已经在 WebView 中。** 是否考虑收回到 Go，需要比较这里的绝对秒数、内存、浏览器依赖与 PoToken 的真实浏览器要求，不能仅与过去的 goja 版本比较。PoToken 的 BotGuard/challenge/令牌交换是另一个阶段，本实验没有执行，未宣称移除 WebView 后能完整下载。

## 复现

需 Git、Python 3、Node/npm 和 Go 1.27.4；macOS 原生 WebView 对照需要 CGO/Xcode。仅独立实验 module 新增原生 provider 的构建依赖，不修改根 module。

```sh
git clone https://github.com/monkeyWie/gopeed-extension-youtube.git /tmp/gopeed-youtube-player
git -C /tmp/gopeed-youtube-player checkout --detach eeb78d168e053e9a2aad1dbaa309fc11f6992f7c
npm --prefix /tmp/gopeed-youtube-player ci --ignore-scripts --no-audit --no-fund
# 从本实验目录执行：
python3 prepare_player.py --extension-dir /tmp/gopeed-youtube-player
node player_ast_reference.mjs /tmp/gopeed-youtube-player
go test -pgo=off -c -o bin/player-ast.test
go build -pgo=off -o bin/player-webview ./cmd/player-webview
python3 measure_player.py
python3 measure_player.py --report-only
```

本次构建使用 Node v24.23.0；锁文件固定所有 JS 依赖，构建与输入哈希见 [build.json](results/player-ast-2026-12-02/build.json)。CPU 测量时没有并行运行其他构建/测试。
