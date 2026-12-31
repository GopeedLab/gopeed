# [![](_docs/img/banner.svg)](https://gopeed.com)

[![Test Status](https://github.com/GopeedLab/gopeed/workflows/test/badge.svg)](https://github.com/GopeedLab/gopeed/actions?query=workflow%3Atest)
[![Codecov](https://codecov.io/gh/GopeedLab/gopeed/branch/main/graph/badge.svg)](https://codecov.io/gh/GopeedLab/gopeed)
[![Release](https://img.shields.io/github/release/GopeedLab/gopeed.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Download](https://img.shields.io/github/downloads/GopeedLab/gopeed/total.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Donate](https://img.shields.io/badge/%24-donate-ff69b4.svg)](https://gopeed.com/docs/donate)
[![WeChat](https://img.shields.io/badge/%E5%BE%AE%E4%BF%A1%E5%85%AC%E4%BC%97%E5%8F%B7-07C160?logo=wechat&logoColor=white)](https://raw.githubusercontent.com/GopeedLab/gopeed/main/_docs/img/weixin.png)
[![Discord](https://img.shields.io/discord/1037992631881449472?label=Discord&logo=discord&style=social)](https://discord.gg/ZUJqJrwCGB)

<a href="https://trendshift.io/repositories/7953" target="_blank"><img src="https://trendshift.io/api/badge/repositories/7953" alt="GopeedLab%2Fgopeed | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/></a>

[官方网站](https://gopeed.com)&nbsp;· [扩展商店](https://gopeed.com/store)&nbsp;· [下载地址](https://gopeed.com/#downloads)&nbsp;|&ensp;[English](/README.md)&nbsp;· **中文**&nbsp;· [日本語](/README_ja-JP.md)&nbsp;· [正體中文](/README_zh-TW.md)&nbsp;· [Tiếng&nbsp;Việt](/README_vi-VN.md)

## 企业赞助

<table>
  <thead>
    <tr>
      <th scope="col">Logo</th>
      <th scope="col">介绍</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td align="center" valign="middle" width="200">
        <a href="https://www.swiftproxy.net/?ref=gopeed"><img src="_docs/img/sponsors/swiftproxy.png" width="180" alt="Swiftproxy"></a>
      </td>
      <td valign="middle">
        Swiftproxy 在全球 220 多个地区提供 9,000 多万个干净的住宅 IP，支持轮换和静态代理，可用于跨地区下载和访问受地理限制的内容。支持灵活的地理位置定位、粘性会话以及 HTTP(S)/SOCKS5 协议。流量不过期，提供免费试用，使用优惠码 PROXY90 可享九折优惠。<br>
        <a href="https://www.swiftproxy.net/?ref=gopeed">了解 Swiftproxy →</a>
      </td>
    </tr>
  </tbody>
</table>

[Become a sponsor](SPONSORSHIP.md)

## 🚀 介绍

**Gopeed（够快下载器）是一款免费开源的现代化高速下载器**，适用于桌面端、移动端和 Web。支持 **HTTP、FTP、HLS、BitTorrent 种子、磁力链接和 ed2k**。

![应用截图](_docs/img/ui-concept-zh-CN.webp)

## ✨ 主要特性

- ⚡ **高速下载** — 多任务并发、HTTP 多连接分段传输和 BitTorrent P2P 下载，充分利用可用带宽。
- 🧲 **多协议支持** — 支持 HTTP/HTTPS、FTP/FTPS/FTPES、HLS、BitTorrent 种子、磁力链接和 ed2k 链接。FTP 支持下载文件和目录，HLS 支持将点播 `.m3u8` 的分片合并为一个可播放文件。
- 🌱 **完整 BT 能力** — 支持 DHT 节点发现、uTP 传输、Web Seed、按文件选择下载、Tracker 管理（含 WebTorrent Tracker）、Peer/分片统计，以及按分享率或时间控制做种。
- 📋 **实用任务管理** — 暂停、续传、重试、批量操作、搜索、状态筛选、下载分类和启动恢复。
- 🪶 **轻量原生体验** — 主界面使用 Flutter 原生渲染，非 Electron，非 WebView 的套壳，安装包更轻量、运行开销更低、响应更流畅。
- 💻 **全平台覆盖** — 支持 Windows、macOS、Linux、Android、iOS 和 Web，并提供 Docker、QNAP 部署方式。
- 🎨 **个性化主题** — 支持跟随系统、浅色、深色三种模式，以及 8 种主题强调色。
- 📐 **响应式界面** — 任务列表、导航、设置和详情视图会针对手机、平板及可调整大小的桌面窗口自动布局。
- 🗣️ **20+ 种界面语言** — 支持简体中文、繁体中文、英语、日语、韩语等多种语言。
- 🌐 **浏览器接管** — 支持 Chrome、Edge、Firefox 等兼容浏览器，将下载任务直接发送到 Gopeed。
- 🧩 **JavaScript 扩展** — 扩展视频网站、AI 模型站、网盘等更多下载源。
- 🎬 **内置 FFmpeg** — JavaScript 扩展可直接调用随 Gopeed 分发的 WebAssembly 运行时，将独立视频轨与音频轨免转码合并。
- 🤖 **AI 接入** — 开放 MCP 接口，可接入 AI Agent，通过自然语言创建、查询和管理下载任务。
- 🔌 **开放接口** — 通过 REST API、CLI、带身份认证的 Web UI、Webhook 和下载后脚本进行自动化。
- 🛠️ **常用内置能力** — 自定义 Header 与 User-Agent、代理、GitHub 镜像、通知和自动解压。

## 🤖 AI 接入

将 Gopeed 接入 AI Agent 后，可以通过自然语言管理下载。**收到任何受支持的下载 URL/URI，都应先调用 `resolve_task`**；该步骤会自动匹配已启用扩展的 `onResolve`。随后必须根据返回的数据形态创建任务：

- **返回了资源 `id`：** 将其作为 `rid` 传给 `create_task`。BT 多文件资源通过 `opts.selectFiles` 传入用户选择的原始文件索引。
- **没有 `id`，而是返回独立的 `res.files`：** 先让用户选择文件，再对每个选中的文件调用 `create_task`，传入完整的 `file.req`，并设置 `opts: { name: file.name }`。必须原样保留 `file.req`，包括 `labels`、请求头和其他字段。不同扩展文件可能具有相同 URL，依靠 labels 区分处理方式；不要根据 URL 重新拼装请求。

REST 客户端可以通过 `POST /api/v1/tasks/batch` 一次提交多个独立文件。每个成员都应使用扩展返回的完整请求：

```js
const reqs = selectedFiles.map((file) => ({
  req: file.req, // 原样保留 labels 和其他全部字段
  opts: { name: file.name },
}));
await fetch(`${baseUrl}/api/v1/tasks/batch`, {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ reqs }),
});
```

资源 ID 方式则使用 `{ "rid": result.id, "opts": { "selectFiles": [...] } }`。不要在解析前将新拼装的原始 URL 直接传给 `create_task`，否则会绕过 URL 匹配扩展。

例如 YouTube 扩展可能返回独立的视频和字幕资源，即使它们的请求 URL 相同，也必须原样传回各自的 `file.req`，由其中的 labels 决定扩展如何处理。

| Tool | 功能说明 |
| --- | --- |
| `resolve_task` | 对受支持的 URL/URI 先行解析，自动运行匹配的扩展，并返回资源 ID 或独立文件列表。 |
| `create_task` | 使用解析后的 `rid`，或完整保留 labels 的扩展 `file.req` 创建任务。 |
| `list_tasks` | 查询任务列表，并可按任务 ID 或状态筛选。 |
| `get_task` | 获取单个任务的请求、资源、选项及当前进度等完整信息。 |
| `get_task_status` | 获取单个任务的轻量运行状态和各文件下载进度。 |
| `get_task_stats` | 获取协议相关统计信息，包括 HTTP 连接或 BitTorrent Peer 与做种数据。 |
| `pause_task` | 暂停任务。 |
| `continue_task` | 继续已暂停或失败的任务。 |
| `delete_task` | 删除任务，并可选择同时删除已下载文件。 |
| `list_extensions`, `get_extension` | 查看已装扩展的版本、启用状态和设置项。 |
| `install_extension` | 从 Git 仓库地址（可带 `#子目录`）或 Gopeed 主机上的开发目录绝对路径安装扩展。 |
| `set_extension_enabled`, `update_extension_settings` | 启用、停用扩展，或修改指定的设置项。 |
| `check_extension_update`, `update_extension` | 根据扩展清单里的仓库检查并安装更新。 |
| `uninstall_extension` | 卸载扩展并删除其存储数据，保留开发目录中的源码。 |

开发时先按模板要求构建扩展，再调用 `install_extension`，传入 Gopeed 所在主机可访问的项目绝对路径，例如 `{"path":"/work/gopeed-extension-album"}`。从 Git 仓库安装可传 `{"url":"https://github.com/owner/repository#extensions/album"}`。

安装后用返回的标识调用 `get_extension`。对于解析类扩展，再用样例链接调用 `resolve_task`，核对解析出的文件。

## ⬇️ 下载

- [官方网站下载](https://gopeed.com)
- [GitHub Releases](https://github.com/GopeedLab/gopeed/releases/latest)

### 🛠️ 命令行工具

从 GitHub Releases 下载对应平台的 `gopeed-cli-v<版本>-<平台>-<架构>.zip`，解压后运行目录里的 `gopeed`（Windows 为 `gopeed.exe`）。Intel Mac 选择 `macos-amd64`，Apple Silicon 选择 `macos-arm64`。

扩展需要 WebView 时，可以用 `--webview-provider rpc` 连接外部服务。

```sh
gopeed -D ./downloads https://example.com/demo.zip
gopeed resolve --extension ./my-extension https://example.com/page
gopeed --extension ./my-extension -D ./downloads --format json https://example.com/page
gopeed ext eval -e 'gopeed.host.env.version'
```

默认下载时在标准输出原地刷新进度条，成功后显示保存目录，失败时显示原因。`resolve` 预览文件名和大小。`--extension` 在本次调用中加载含有 manifest 的本地目录，下载时在同一进程内保存扩展解析出的全部文件。

三个命令都支持 `--format json`。成功下载后，标准输出写入一个对象，例如 `{"status":"completed","files":[{"path":"/downloads/demo.zip","relativePath":"demo.zip","size":1024}]}`。用绝对路径 `path` 读取文件，用 `size` 断言字节数。输出目录内的文件还包含 `relativePath`，保留实际落盘的子目录和文件名，各平台统一用 `/` 分隔。`resolve` 返回解析结果，`ext eval` 返回脚本值。执行失败时返回 `{"status":"failed","error":"…"}`，进程以非零状态退出。JSON 模式下，日志写入标准错误。加上 `--verbose` 可以在标准错误查看实时进度条。

指定 `--proxy http://127.0.0.1:7890` 可以让资源解析、扩展的 fetch 请求和下载使用同一代理。运行 `gopeed --help` 查看设置、标签和 WebView RPC 参数。

扩展自动化测试可以启动 `gopeed ext host --stdio --extension ./my-extension`，在多次请求之间保留预览状态和 Blob URL。请求格式、下载目录和退出方式见 [stdio Host 协议](_docs/cli-stdio-host.md)。

## 🔌 浏览器扩展

Gopeed 还提供了浏览器扩展用于接管浏览器下载，支持 Chrome、Edge、Firefox 等浏览器，具体请参考：[https://github.com/GopeedLab/browser-extension](https://github.com/GopeedLab/browser-extension)

## 📱 微信公众号

关注公众号获取项目最新动态和资讯。

<img src="_docs/img/weixin.png" width="200" />

## 💝 赞助

如果觉得项目对你有帮助，请考虑[赞助](https://gopeed.com/docs/donate)以支持这个项目的发展，非常感谢！

## 👨‍💻 开发

Flutter 应用位于 `ui/flutter`。Windows、macOS 和 Linux 通过 Dart FFI 调用 Go 核心，Android 和 iOS 通过平台通道与 gomobile 调用。Flutter Web 使用 Go REST API，原生客户端也可以开启该 API 供外部集成使用。

### 🌍 环境要求

1. Go 1.27.4
2. Flutter 3.41.6

### 📋 克隆项目

```bash
git clone git@github.com:GopeedLab/gopeed.git
```

### 🤝 贡献代码

请参考[贡献指南](CONTRIBUTING_zh-CN.md)

### 🏗️ 编译

#### 桌面端

首先需要按照[flutter desktop 官网文档](https://docs.flutter.dev/development/platform-integration/desktop)进行环境配置，然后需要准备好`cgo`环境，具体可以自行搜索。

构建命令：

- windows

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/windows/libgopeed.dll github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build windows
```

- macos

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/macos/Frameworks/libgopeed.dylib github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build macos
```

- linux

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/linux/bundle/lib/libgopeed.so github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build linux
```

#### 移动端

同样的也是需要准备好`cgo`环境，接着安装`gomobile`：

```bash
go install golang.org/x/mobile/cmd/gomobile@latest
go get golang.org/x/mobile/bind
gomobile init
```

构建命令：

- android

```bash
gomobile bind -tags nosqlite -ldflags="-w -s -checklinkname=0" -o ui/flutter/android/app/libs/libgopeed.aar -target=android -androidapi 21 -javapkg="com.gopeed" github.com/GopeedLab/gopeed/bind/mobile
cd ui/flutter
flutter build apk
```

- ios

```bash
gomobile bind -tags nosqlite -ldflags="-w -s" -o ui/flutter/ios/Frameworks/Libgopeed.xcframework -target=ios github.com/GopeedLab/gopeed/bind/mobile
cd ui/flutter
flutter build ios --no-codesign
```

#### Web 端

构建命令：

```bash
cd ui/flutter
flutter build web
cd ../../
rm -rf cmd/web/dist
cp -r ui/flutter/build/web cmd/web/dist
CGO_ENABLED=0 go build -tags nosqlite,web -ldflags="-s -w" -o bin/ github.com/GopeedLab/gopeed/cmd/web
```

## ❤️ 感谢

### 贡献者

<a href="https://github.com/GopeedLab/gopeed/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=GopeedLab/gopeed" />
</a>

### JetBrains

[![goland](_docs/img/goland.svg)](https://www.jetbrains.com/?from=gopeed)

## 开源许可

基于 [GPLv3](LICENSE) 协议开源。
