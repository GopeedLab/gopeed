# [![](_docs/img/banner.svg)](https://gopeed.com)

[![Test Status](https://github.com/GopeedLab/gopeed/workflows/test/badge.svg)](https://github.com/GopeedLab/gopeed/actions?query=workflow%3Atest)
[![Codecov](https://codecov.io/gh/GopeedLab/gopeed/branch/main/graph/badge.svg)](https://codecov.io/gh/GopeedLab/gopeed)
[![Release](https://img.shields.io/github/release/GopeedLab/gopeed.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Download](https://img.shields.io/github/downloads/GopeedLab/gopeed/total.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Donate](https://img.shields.io/badge/%24-donate-ff69b4.svg)](https://gopeed.com/docs/donate)
[![WeChat](https://img.shields.io/badge/%E5%BE%AE%E4%BF%A1%E5%85%AC%E4%BC%97%E5%8F%B7-07C160?logo=wechat&logoColor=white)](https://raw.githubusercontent.com/GopeedLab/gopeed/main/_docs/img/weixin.png)
[![Discord](https://img.shields.io/discord/1037992631881449472?label=Discord&logo=discord&style=social)](https://discord.gg/ZUJqJrwCGB)

<a href="https://trendshift.io/repositories/7953" target="_blank"><img src="https://trendshift.io/api/badge/repositories/7953" alt="GopeedLab%2Fgopeed | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/></a>

<table width="100%">
  <tr>
    <td width="1200"><a href="https://gopeed.com">官方網站</a> · <a href="https://gopeed.com/store">擴充商店</a> · <a href="https://gopeed.com/#downloads">下載連結</a></td>
    <td width="45%" align="right"><a href="/README.md">English</a> · <a href="/README_zh-CN.md">中文</a> · <a href="/README_ja-JP.md">日本語</a> · <a href="/README_zh-TW.md">正體中文</a> · <a href="/README_vi-VN.md">Tiếng Việt</a></td>
  </tr>
</table>

## 企業贊助

<table>
  <thead>
    <tr>
      <th scope="col">Logo</th>
      <th scope="col">介紹</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td align="center" valign="middle" width="200">
        <a href="https://www.swiftproxy.net/?ref=gopeed"><img src="_docs/img/sponsors/swiftproxy.png" width="180" alt="Swiftproxy"></a>
      </td>
      <td valign="middle">
        Swiftproxy 在全球 220 多個地區提供 9,000 多萬個乾淨的住宅 IP，支援輪替和靜態代理，可用於跨地區下載和存取受地理限制的內容。支援彈性的地理位置定位、黏性工作階段，以及 HTTP(S)/SOCKS5 協定。流量不會過期，提供免費試用，使用優惠碼 PROXY90 可享九折優惠。<br>
        <a href="https://www.swiftproxy.net/?ref=gopeed">瞭解 Swiftproxy →</a>
      </td>
    </tr>
  </tbody>
</table>

[成為贊助者](SPONSORSHIP.md#中文)

## 🚀 簡介

**Gopeed 是一款免費開源的現代化高速下載器**，適用於桌面、行動裝置和 Web。支援 **HTTP、FTP、HLS、BitTorrent 種子、磁力連結和 ed2k**。

![應用程式截圖](_docs/img/ui-concept-en.webp)

## ✨ 主要功能

- ⚡ **高速下載** — 多任務並行、HTTP 多連線分段傳輸與 BitTorrent P2P 下載，充分利用可用頻寬。
- 🧲 **多協定支援** — 支援 HTTP/HTTPS、FTP/FTPS/FTPES、HLS、BitTorrent 種子、磁力連結和 ed2k 連結。FTP 可下載檔案和目錄，HLS 可將隨選播放的 `.m3u8` 片段合併成單一可播放檔案。
- 🌱 **完整 BT 功能** — 支援 DHT 節點探索、uTP 傳輸、Web Seed、逐檔選擇、Tracker 管理（含 WebTorrent Tracker）、Peer/分片統計，以及依分享率或時間控制做種。
- 📋 **實用任務管理** — 暫停、續傳、重試、批次操作、搜尋、狀態篩選、分類及啟動恢復。
- 🪶 **輕量原生體驗** — 主介面使用 Flutter 原生渲染，非 Electron，非 WebView 套殼，安裝包更輕量、執行開銷更低、操作回應更流暢。
- 💻 **跨平台** — 支援 Windows、macOS、Linux、Android、iOS、Web、Docker 與 QNAP。
- 🎨 **個人化主題** — 支援跟隨系統、淺色、深色模式及 8 種主題強調色。
- 📐 **響應式介面** — 任務列表、導覽、設定與詳細資訊會配合手機、平板及可調整大小的桌面視窗自動配置。
- 🗣️ **20+ 種介面語言** — 支援繁體中文、簡體中文、英文、日文、韓文等多種語言。
- 🌐 **瀏覽器整合** — 可接管 Chrome、Edge、Firefox 等相容瀏覽器的下載。
- 🧩 **JavaScript 擴充** — 新增影音網站、AI 模型平台、雲端儲存等下載來源。
- 🎬 **內建 FFmpeg** — JavaScript 擴充功能可呼叫隨 Gopeed 發佈的 WebAssembly 執行環境，直接合併獨立的視訊與音訊軌，無需重新編碼。
- 🤖 **AI 整合** — 提供 MCP 介面，可串接相容的 AI Agent，以自然語言建立、查詢及管理下載任務。
- 🔌 **開放介面** — 支援 REST API、CLI、認證 Web UI、Webhook 及下載後腳本。
- 🛠️ **實用內建能力** — 自訂 Header/User-Agent、Proxy、GitHub 鏡像、通知及自動解壓縮。

## 🤖 AI 整合

將 Gopeed 與 AI Agent 串接後，即可透過自然語言管理下載。例如，直接對 AI Agent 說：

> 幫我下載最新的 Gopeed Windows 用戶端

| Tool | 功能說明 |
| --- | --- |
| `resolve_task` | 解析下載 URL 或 URI，在建立任務前回傳資源資訊及檔案清單。 |
| `create_task` | 使用已解析的資源 ID 或直接下載請求建立並啟動任務。 |
| `list_tasks` | 查詢任務清單，並可依任務 ID 或狀態篩選。 |
| `get_task` | 取得單一任務的請求、資源、選項及目前進度等完整資訊。 |
| `get_task_status` | 取得單一任務的簡要執行狀態及各檔案下載進度。 |
| `get_task_stats` | 取得協定相關統計資訊，包括 HTTP 連線或 BitTorrent Peer 與做種資料。 |
| `pause_task` | 暫停任務。 |
| `continue_task` | 繼續已暫停或失敗的任務。 |
| `delete_task` | 刪除任務，並可選擇同時刪除已下載檔案。 |
| `list_extensions`, `get_extension` | 查看已安裝擴充功能的版本、啟用狀態與設定項目。 |
| `install_extension` | 從 Git 儲存庫網址（可附加 `#子目錄`）或 Gopeed 主機上的開發目錄絕對路徑安裝。 |
| `set_extension_enabled`, `update_extension_settings` | 啟用或停用擴充功能，或修改指定的設定項目。 |
| `check_extension_update`, `update_extension` | 依據擴充功能資訊清單中的儲存庫檢查並安裝更新。 |
| `uninstall_extension` | 解除安裝擴充功能並刪除其儲存資料，保留開發目錄中的原始碼。 |

開發時，依範本需要建置擴充功能，再呼叫 `install_extension`，傳入 Gopeed 主機可存取的專案絕對路徑，例如 `{"path":"/work/gopeed-extension-album"}`。從 Git 儲存庫安裝可傳入 `{"url":"https://github.com/owner/repository#extensions/album"}`。

安裝後，以傳回的識別碼呼叫 `get_extension`。對於解析連結的擴充功能，可再以範例網址呼叫 `resolve_task`，核對解析出的檔案。

## ⬇️ 下載

- [官方網站下載](https://gopeed.com)
- [GitHub Releases](https://github.com/GopeedLab/gopeed/releases/latest)

### 🛠️ 命令列工具

從 GitHub Releases 下載對應平台的 `gopeed-cli-v<版本>-<平台>-<架構>.zip`，解壓後執行 `gopeed`（Windows 為 `gopeed.exe`）。Intel Mac 使用 `macos-amd64`，Apple Silicon 使用 `macos-arm64`。

```sh
gopeed -D ./downloads https://example.com/demo.zip
gopeed resolve --extension ./my-extension https://example.com/page
gopeed --extension ./my-extension -D ./downloads --format json https://example.com/page
gopeed ext eval -e 'gopeed.host.env.version'
```

下載時預設顯示進度。`resolve` 可預覽檔案，`--extension` 指向含有 `manifest.json` 的目錄。加上 `--format json` 可取得解析結果或已下載檔案的路徑與大小。

用 `--proxy http://127.0.0.1:7890` 指定解析及下載使用的代理。擴充功能需要 WebView 時可用 `--webview-provider rpc` 連線至外部服務。執行 `gopeed --help` 查看完整選項。

## 📱 微信公眾號

關注公眾號獲取項目最新動態和資訊。

<img src="_docs/img/weixin.png" width="200" />

## 💝 贊助

如果你認為該項目對你有所幫助，請考慮[贊助](https://gopeed.com/docs/donate)以支持該項目的持續發展，謝謝！

## 👨‍💻 開發

Flutter 應用程式位於 `ui/flutter`。Windows、macOS 和 Linux 透過 Dart FFI 呼叫 Go 核心，Android 和 iOS 則使用平台通道與 gomobile。Flutter Web 使用 Go REST API，原生用戶端也可啟用該 API 供外部整合使用。

### 🌍 開發環境

1. Go 1.27.4
2. Flutter 3.41.6

### 📋 克隆項目

```bash
git clone git@github.com:GopeedLab/gopeed.git
```

### 🤝 協助開發

請參考[協助指南](CONTRIBUTING_zh-TW.md)

### 🏗️ 編譯

#### 桌面端

首先需要按照[flutter desktop 官方文檔](https://docs.flutter.dev/development/platform-integration/desktop)配置開發環境，並準備好`cgo`環境，具體方法可以自行搜索。

組建指令：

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

#### 移動設備

需要`cgo`環境，並安裝`gomobile`：

```bash
go install golang.org/x/mobile/cmd/gomobile@latest
go get golang.org/x/mobile/bind
gomobile init
```

組建指令：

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

#### 網頁端

組建指令：

```bash
cd ui/flutter
flutter build web
cd ../../
rm -rf cmd/web/dist
cp -r ui/flutter/build/web cmd/web/dist
CGO_ENABLED=0 go build -tags nosqlite,web -ldflags="-s -w" -o bin/ github.com/GopeedLab/gopeed/cmd/web
```

## ❤️ 感謝

### 貢獻者

<a href="https://github.com/GopeedLab/gopeed/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=GopeedLab/gopeed" />
</a>

### JetBrains

[![goland](_docs/img/goland.svg)](https://www.jetbrains.com/?from=gopeed)

## 軟體許可

該軟體遵循 [GPLv3](LICENSE) 。
