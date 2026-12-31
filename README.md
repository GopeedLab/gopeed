# [![](_docs/img/banner.svg)](https://gopeed.com)

[![Test Status](https://github.com/GopeedLab/gopeed/workflows/test/badge.svg)](https://github.com/GopeedLab/gopeed/actions?query=workflow%3Atest)
[![Codecov](https://codecov.io/gh/GopeedLab/gopeed/branch/main/graph/badge.svg)](https://codecov.io/gh/GopeedLab/gopeed)
[![Release](https://img.shields.io/github/release/GopeedLab/gopeed.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Download](https://img.shields.io/github/downloads/GopeedLab/gopeed/total.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Donate](https://img.shields.io/badge/%24-donate-ff69b4.svg)](https://gopeed.com/docs/donate)
[![WeChat](https://img.shields.io/badge/WeChat%20Official%20Account-07C160?logo=wechat&logoColor=white)](https://raw.githubusercontent.com/GopeedLab/gopeed/main/_docs/img/weixin.png)
[![Discord](https://img.shields.io/discord/1037992631881449472?label=Discord&logo=discord&style=social)](https://discord.gg/ZUJqJrwCGB)

<a href="https://trendshift.io/repositories/7953" target="_blank"><img src="https://trendshift.io/api/badge/repositories/7953" alt="GopeedLab%2Fgopeed | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/></a>

[Official&nbsp;Website](https://gopeed.com)&nbsp;· [Extension&nbsp;Store](https://gopeed.com/store)&nbsp;· [Download](https://gopeed.com/#downloads)&nbsp;|&ensp;**English**&nbsp;· [中文](/README_zh-CN.md)&nbsp;· [日本語](/README_ja-JP.md)&nbsp;· [正體中文](/README_zh-TW.md)&nbsp;· [Tiếng&nbsp;Việt](/README_vi-VN.md)

## Sponsors

<table>
  <thead>
    <tr>
      <th scope="col">Logo</th>
      <th scope="col">Description</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td align="center" valign="middle" width="200">
        <a href="https://www.swiftproxy.net/?ref=gopeed"><img src="_docs/img/sponsors/swiftproxy.png" width="180" alt="Swiftproxy"></a>
      </td>
      <td valign="middle">
        Swiftproxy offers 90M+ clean residential IPs across 220+ locations, with rotating and static proxies for cross-region downloads and accessing geo-restricted content. Supports flexible geo-targeting, sticky sessions, and HTTP(S)/SOCKS5 protocols. Enjoy non-expiring traffic, free testing, and 10% off with code PROXY90.<br>
        <a href="https://www.swiftproxy.net/?ref=gopeed">Explore Swiftproxy →</a>
      </td>
    </tr>
  </tbody>
</table>

[Become a sponsor](SPONSORSHIP.md)

## 🚀 Introduction

**Gopeed is a modern, high-speed download manager for desktop, mobile, and the web.** It’s free and open source, with support for **HTTP, FTP, HLS, BitTorrent files, magnet links, and ed2k**.

![Application screenshot](_docs/img/ui-concept-en.webp)

## ✨ Features

- ⚡ **High-speed downloads** — combine concurrent tasks, multi-connection HTTP transfers, and peer-to-peer BitTorrent downloads to make the most of your bandwidth.
- 🧲 **Multiple protocols** — download via HTTP/HTTPS, FTP/FTPS/FTPES, HLS, BitTorrent, magnet links, and ed2k. FTP supports files and directories. HLS downloads merge on-demand `.m3u8` segments into a single playable file.
- 🌱 **Full-featured BitTorrent** — use DHT peer discovery, uTP transport, Web Seeds, selective file downloads, tracker management (including WebTorrent trackers), peer and piece statistics, and ratio- or time-based seeding limits.
- 📋 **Flexible task management** — pause, resume, retry, run batch operations, search, filter by status, organize with categories, and recover tasks after a restart.
- 🪶 **Lightweight native experience** — the main interface is rendered natively with Flutter. No Electron. No WebView shell. Enjoy a smaller footprint, lower overhead, and responsive performance.
- 💻 **Cross-platform** — available for Windows, macOS, Linux, Android, iOS, and the web, with Docker and QNAP deployment options.
- 🎨 **Customizable appearance** — follow your system theme or choose light or dark mode, with eight accent colors.
- 📐 **Responsive interface** — task lists, navigation, settings, and detail views adapt to phones, tablets, and resizable desktop windows.
- 🗣️ **Available in 20+ languages** — including English, Simplified and Traditional Chinese, Japanese, Korean, and many more.
- 🌐 **Browser integration** — send downloads from Chrome, Edge, Firefox, and other compatible browsers directly to Gopeed.
- 🧩 **JavaScript extensions** — add support for video platforms, AI model hubs, cloud storage services, and other download sources.
- 🎬 **Built-in FFmpeg** — JavaScript extensions can use the bundled WebAssembly runtime to merge separate video and audio tracks without re-encoding.
- 🤖 **AI integration** — use Gopeed's MCP endpoint to connect compatible AI agents and create, inspect, or manage downloads with natural language.
- 🔌 **Automation-ready** — integrate with Gopeed through its REST API, CLI, authenticated web UI, webhooks, and post-download scripts.
- 🛠️ **Built-in essentials** — customize headers and the User-Agent, use proxies and GitHub mirrors, receive notifications, and extract archives automatically.

## 🤖 AI Integration

Connect Gopeed to an AI agent and manage downloads with natural language. For every supported URL or URI, the agent should call `resolve_task` first; this runs matching enabled extensions. Then create tasks according to the returned shape:

- **A resource `id` is returned:** pass it as `rid` to `create_task`. For multi-file BitTorrent resources, pass the selected original indexes in `opts.selectFiles`.
- **Independent `res.files` are returned without an `id`:** let the user select files, then call `create_task` once per selected file with the complete `file.req` and `opts: { name: file.name }`. Preserve `file.req` exactly, including `labels`, headers, and other fields. Different extension files may share the same URL and rely on labels to select their processing path; never reconstruct the request from the URL.

For REST clients, submit selected independent files together through `POST /api/v1/tasks/batch` in `reqs`. Build each member from the complete extension request:

```js
const reqs = selectedFiles.map((file) => ({
  req: file.req, // preserve labels and every other field
  opts: { name: file.name },
}));
await fetch(`${baseUrl}/api/v1/tasks/batch`, {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ reqs }),
});
```

Resource-ID tasks use `{ rid: result.id, opts: { selectFiles: [...] } }`. Do not call `create_task` with a newly constructed raw URL before resolving it, because that bypasses URL-matching extensions.

Example: a YouTube extension can return separate video and subtitle resources whose request URLs may be identical. Pass each selected `file.req` unchanged so its labels tell the extension how to process it.

| Tool | Description |
| --- | --- |
| `resolve_task` | Always resolve a supported URL or URI first; runs matching extensions and returns a resource ID or independent files. |
| `create_task` | Create from a resolved `rid`, or from an exact extension-provided `file.req` with its labels preserved. |
| `list_tasks` | List tasks, optionally filtering them by ID or status. |
| `get_task` | Get the request, resource, options, and current progress for one task. |
| `get_task_status` | Get lightweight runtime status and per-file progress for one task. |
| `get_task_stats` | Get protocol-specific statistics, including HTTP connections or BitTorrent peers and seeding data. |
| `pause_task` | Pause a task. |
| `continue_task` | Continue a paused or failed task. |
| `delete_task` | Delete a task, optionally deleting its downloaded files. |
| `list_extensions`, `get_extension` | Inspect installed extensions, their versions, enabled state, and declared settings. |
| `install_extension` | Install from a Git repository URL (optionally with `#subdirectory`) or an absolute development folder on the Gopeed host. |
| `set_extension_enabled`, `update_extension_settings` | Enable or disable an extension, or change individual manifest settings. |
| `check_extension_update`, `update_extension` | Check the manifest repository for an update and install it. |
| `uninstall_extension` | Remove the extension and its stored data. Development source folders are kept. |

For a local development install, build the extension if needed, then call `install_extension` with the absolute project directory as seen by Gopeed. For example, pass `{"path":"/work/gopeed-extension-album"}`. Pass `{"url":"https://github.com/owner/repository#extensions/album"}` for an extension in a Git repository.

After installation, use the returned identity with `get_extension`. For a resolver extension, call `resolve_task` on a sample URL and check the expected files.

## ⬇️ Download

- [Official Download](https://gopeed.com)
- [GitHub Releases](https://github.com/GopeedLab/gopeed/releases/latest)

### 🛠️ Command-line tool

Download `gopeed-cli-v<version>-<platform>-<arch>.zip` for your platform and run `gopeed` (`gopeed.exe` on Windows) inside the extracted folder. Intel Macs use `macos-amd64` and Apple Silicon uses `macos-arm64`.

Use `--webview-provider rpc` to connect an extension to an external WebView service.

```sh
gopeed -D ./downloads https://example.com/demo.zip
gopeed resolve --extension ./my-extension https://example.com/page
gopeed --extension ./my-extension -D ./downloads --format json https://example.com/page
gopeed ext eval -e 'gopeed.host.env.version'
```

By default, downloads refresh the progress bar in place on stdout. The final line shows the saving directory on success or the reason on failure. Use `resolve` to preview filenames and sizes. Pass the directory containing a manifest to `--extension` to load it for one invocation. Downloads save all files returned by the extension in the same session.

All three commands accept `--format json`. A successful download writes one object to stdout, for example `{"status":"completed","files":[{"path":"/downloads/demo.zip","relativePath":"demo.zip","size":1024}]}`. Use the absolute `path` to read a saved file and `size` for its byte count. For files inside the output directory, `relativePath` gives the actual saved name and subdirectories with `/` separators on every platform. Resolve returns the resolved resource and eval returns the script value. A failed operation returns `{"status":"failed","error":"…"}` and exits with a nonzero status. In JSON mode, logs go to stderr. Add `--verbose` to see the progress bar on stderr during the download.

Pass `--proxy http://127.0.0.1:7890` to route resolution, extension fetches and downloads through the same proxy. Run `gopeed --help` for settings, labels and WebView RPC options.

For automated extension tests, start `gopeed ext host --stdio --extension ./my-extension`. It keeps previews and Blob URLs alive across requests. See the [stdio host protocol](_docs/cli-stdio-host.md) for framing, downloads and cleanup.

## 🔌 Browser Extension

Use the Gopeed browser extension to send downloads from Chrome, Edge, Firefox, and other compatible browsers directly to Gopeed: [GopeedLab/browser-extension](https://github.com/GopeedLab/browser-extension)

## 📱 WeChat Official Account

Follow Gopeed's official WeChat account for updates and news.

<img src="_docs/img/weixin.png" width="200" />

## 💝 Donate

If Gopeed is useful to you, please consider [supporting its development](https://gopeed.com/docs/donate). Thank you!

## 👨‍💻 Development

The Flutter app lives in `ui/flutter`. Windows, macOS, and Linux call the Go core through Dart FFI. Android and iOS use platform channels and gomobile. Flutter Web uses the Go REST API, which native clients can also enable for external integrations.

### 🌍 Environment

1. Go 1.27.4
2. Flutter 3.41.6

### 📋 Clone

```bash
git clone git@github.com:GopeedLab/gopeed.git
```

### 🤝 Contributing

See [CONTRIBUTING.md](/CONTRIBUTING.md).

### 🏗️ Build

#### Desktop

Set up Flutter desktop development using the official [Flutter desktop guide](https://docs.flutter.dev/development/platform-integration/desktop), and make sure a working C toolchain is available for cgo. Then run the commands for your platform.

Commands:

- Windows

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/windows/libgopeed.dll github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build windows
```

- macOS

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/macos/Frameworks/libgopeed.dylib github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build macos
```

- Linux

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/linux/bundle/lib/libgopeed.so github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build linux
```

#### Mobile

Mobile builds also require a working cgo toolchain. Install and initialize `gomobile`:

```bash
go install golang.org/x/mobile/cmd/gomobile@latest
go get golang.org/x/mobile/bind
gomobile init
```

Commands:

- Android

```bash
gomobile bind -tags nosqlite -ldflags="-w -s -checklinkname=0" -o ui/flutter/android/app/libs/libgopeed.aar -target=android -androidapi 21 -javapkg="com.gopeed" github.com/GopeedLab/gopeed/bind/mobile
cd ui/flutter
flutter build apk
```

- iOS

```bash
gomobile bind -tags nosqlite -ldflags="-w -s" -o ui/flutter/ios/Frameworks/Libgopeed.xcframework -target=ios github.com/GopeedLab/gopeed/bind/mobile
cd ui/flutter
flutter build ios --no-codesign
```

#### Web

Build the web app and server:

```bash
cd ui/flutter
flutter build web
cd ../../
rm -rf cmd/web/dist
cp -r ui/flutter/build/web cmd/web/dist
CGO_ENABLED=0 go build -tags nosqlite,web -ldflags="-s -w" -o bin/ github.com/GopeedLab/gopeed/cmd/web
```

## ❤️ Credits

### 👥 Contributors

<a href="https://github.com/GopeedLab/gopeed/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=GopeedLab/gopeed" />
</a>

### 🏢 JetBrains

[![goland](_docs/img/goland.svg)](https://www.jetbrains.com/?from=gopeed)

## 📄 License

[GPLv3](LICENSE)
