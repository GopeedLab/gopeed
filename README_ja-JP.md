# [![](_docs/img/banner.svg)](https://gopeed.com)

[![Test Status](https://github.com/GopeedLab/gopeed/workflows/test/badge.svg)](https://github.com/GopeedLab/gopeed/actions?query=workflow%3Atest)
[![Codecov](https://codecov.io/gh/GopeedLab/gopeed/branch/main/graph/badge.svg)](https://codecov.io/gh/GopeedLab/gopeed)
[![Release](https://img.shields.io/github/release/GopeedLab/gopeed.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Download](https://img.shields.io/github/downloads/GopeedLab/gopeed/total.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Donate](https://img.shields.io/badge/%24-donate-ff69b4.svg)](https://gopeed.com/docs/donate)
[![WeChat](https://img.shields.io/badge/WeChat%20Official%20Account-07C160?logo=wechat&logoColor=white)](https://raw.githubusercontent.com/GopeedLab/gopeed/main/_docs/img/weixin.png)
[![Discord](https://img.shields.io/discord/1037992631881449472?label=Discord&logo=discord&style=social)](https://discord.gg/ZUJqJrwCGB)

<a href="https://trendshift.io/repositories/7953" target="_blank"><img src="https://trendshift.io/api/badge/repositories/7953" alt="GopeedLab%2Fgopeed | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/></a>

<table width="100%">
  <tr>
    <td width="1200"><a href="https://gopeed.com">公式サイト</a> · <a href="https://gopeed.com/store">拡張機能ストア</a> · <a href="https://gopeed.com/#downloads">ダウンロード</a></td>
    <td width="45%" align="right"><a href="/README.md">English</a> · <a href="/README_zh-CN.md">中文</a> · <a href="/README_ja-JP.md">日本語</a> · <a href="/README_zh-TW.md">正體中文</a> · <a href="/README_vi-VN.md">Tiếng Việt</a></td>
  </tr>
</table>

## 企業スポンサー

<table>
  <thead>
    <tr>
      <th scope="col">ロゴ</th>
      <th scope="col">紹介</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td align="center" valign="middle" width="200">
        <a href="https://www.swiftproxy.net/?ref=gopeed"><img src="_docs/img/sponsors/swiftproxy.png" width="180" alt="Swiftproxy"></a>
      </td>
      <td valign="middle">
        Swiftproxy は世界 220 以上の地域で 9,000 万以上のクリーンな住宅用 IP を提供しています。ローテーション型と固定型のプロキシは、地域をまたいだダウンロードや地域制限のあるコンテンツへのアクセスに利用できます。柔軟な地域指定、スティッキーセッション、HTTP(S)/SOCKS5 に対応しています。通信量に有効期限はなく、無料で試せます。クーポンコード PROXY90 で 10% 割引になります。<br>
        <a href="https://www.swiftproxy.net/?ref=gopeed">Swiftproxy の詳細 →</a>
      </td>
    </tr>
  </tbody>
</table>

[スポンサーになる](SPONSORSHIP.md)

## 🚀 はじめに

**Gopeed は、デスクトップ、モバイル、Web で使えるモダンな高速ダウンロードマネージャーです。** 無料のオープンソースソフトウェアで、**HTTP、FTP、HLS、BitTorrent ファイル、マグネットリンク、ed2k** に対応しています。

![アプリのスクリーンショット](_docs/img/ui-concept-en.webp)

## ✨ 主な機能

- ⚡ **高速ダウンロード** — 複数タスク、HTTP のマルチ接続分割転送、BitTorrent の P2P ダウンロードで帯域を最大限に活用します。
- 🧲 **マルチプロトコル** — HTTP/HTTPS、FTP/FTPS/FTPES、HLS、BitTorrent ファイル、マグネットリンク、ed2k リンクに対応します。FTP ではファイルとディレクトリをダウンロードでき、オンデマンド HLS（`.m3u8`）ではセグメントを 1 つの再生可能なファイルにまとめます。
- 🌱 **充実した BT 機能** — DHT によるピア検出、uTP 転送、Web Seed、ファイル選択、トラッカー管理（WebTorrent 対応）、Peer/ピース統計、共有率または時間によるシード制御。
- 📋 **タスク管理** — 一時停止、再開、再試行、一括操作、検索、状態フィルター、カテゴリ、起動時復元。
- 🪶 **軽量なネイティブ体験** — メイン UI は Flutter でネイティブ描画。Electron 非採用。WebView ラッパーでもありません。パッケージサイズと実行時オーバーヘッドを抑え、軽快な応答性を実現します。
- 💻 **クロスプラットフォーム** — Windows、macOS、Linux、Android、iOS、Web、Docker、QNAP に対応。
- 🎨 **カスタマイズ可能なテーマ** — システム連動、ライト、ダークの各モードと 8 色のアクセントカラーに対応。
- 📐 **レスポンシブ UI** — タスクリスト、ナビゲーション、設定、詳細画面がスマートフォン、タブレット、サイズ変更可能なデスクトップウィンドウに適応。
- 🗣️ **20 以上の UI 言語** — 日本語、英語、簡体字・繁体字中国語、韓国語など多くの言語に対応。
- 🌐 **ブラウザー連携** — Chrome、Edge、Firefox などのダウンロードを Gopeed に送信できます。
- 🧩 **JavaScript 拡張** — 動画サイト、AI モデルハブ、クラウドストレージなどのダウンロード元を追加できます。
- 🎬 **FFmpeg 内蔵** — JavaScript 拡張は、Gopeed に同梱された WebAssembly ランタイムで、別々の映像トラックと音声トラックを再エンコードせずに結合できます。
- 🤖 **AI 連携** — MCP インターフェースを通じて対応する AI Agent と連携し、自然言語でダウンロードタスクを作成・確認・管理できます。
- 🔌 **オープンなインターフェース** — REST API、CLI、認証付き Web UI、Webhook、完了後スクリプトに対応。
- 🛠️ **便利な内蔵機能** — カスタム Header/User-Agent、Proxy、GitHub ミラー、通知、自動展開。

## 🤖 AI 連携

Gopeed を AI Agent と連携すると、自然言語でダウンロードを管理できます。たとえば、AI Agent に次のように依頼できます：

> 最新の Gopeed Windows クライアントをダウンロードして

| Tool | 説明 |
| --- | --- |
| `resolve_task` | ダウンロード URL または URI を解析し、タスク作成前にリソース情報とファイル一覧を返します。 |
| `create_task` | 解析済みのリソース ID または直接のダウンロードリクエストからタスクを作成して開始します。 |
| `list_tasks` | タスクを一覧表示し、必要に応じて ID または状態で絞り込みます。 |
| `get_task` | 一つのタスクについて、リクエスト、リソース、オプション、現在の進捗を取得します。 |
| `get_task_status` | 一つのタスクの簡易的な実行状態とファイル別の進捗を取得します。 |
| `get_task_stats` | HTTP 接続数や BitTorrent の Peer・シード情報など、プロトコル固有の統計を取得します。 |
| `pause_task` | タスクを一時停止します。 |
| `continue_task` | 一時停止または失敗したタスクを再開します。 |
| `delete_task` | タスクを削除し、必要に応じてダウンロード済みファイルも削除します。 |
| `list_extensions`, `get_extension` | インストール済みの拡張機能のバージョン、有効状態、設定項目を確認します。 |
| `install_extension` | Git リポジトリの URL（`#サブディレクトリ` を指定可能）または Gopeed ホスト上の開発フォルダの絶対パスからインストールします。 |
| `set_extension_enabled`, `update_extension_settings` | 拡張機能を有効化・無効化したり、個別の設定を変更したりします。 |
| `check_extension_update`, `update_extension` | マニフェストに記載されたリポジトリで更新を確認し、適用します。 |
| `uninstall_extension` | 拡張機能と保存データを削除します。開発フォルダのソースは保持されます。 |

開発時は必要に応じて拡張機能をビルドし、Gopeed ホスト上のプロジェクトの絶対パスを `install_extension` に渡します。例は `{"path":"/work/gopeed-extension-album"}` です。Git リポジトリからインストールする場合は `{"url":"https://github.com/owner/repository#extensions/album"}` を渡します。

インストール後、返された識別子で `get_extension` を呼び出します。リンクを解析する拡張機能は、サンプル URL で `resolve_task` を実行し、期待したファイルが返ることを確認できます。

## ⬇️ インストール

- [公式サイトからダウンロード](https://gopeed.com)
- [GitHub Releases](https://github.com/GopeedLab/gopeed/releases/latest)

### 🛠️ コマンドラインツール

GitHub Releases から対象環境の `gopeed-cli-v<version>-<platform>-<arch>.zip` をダウンロードし、展開したフォルダーの `gopeed`（Windows では `gopeed.exe`）を実行します。Intel Mac は `macos-amd64`、Apple Silicon は `macos-arm64` を選びます。

```sh
gopeed -D ./downloads https://example.com/demo.zip
gopeed resolve --extension ./my-extension https://example.com/page
gopeed --extension ./my-extension -D ./downloads --format json https://example.com/page
gopeed ext eval -e 'gopeed.host.env.version'
```

ダウンロード中は進捗が表示されます。`resolve` で対象ファイルを確認できます。`--extension` には `manifest.json` を含むディレクトリを指定します。`--format json` を付けると、解析結果や保存したファイルのパスとサイズを取得できます。

解析とダウンロードにプロキシを使うには `--proxy http://127.0.0.1:7890` を指定します。拡張機能から WebView を使うには `--webview-provider rpc` で外部サービスに接続します。すべてのオプションは `gopeed --help` で確認できます。

## 📱 WeChat 公式アカウント

公式アカウントをフォローして、最新のアップデートやニュースを入手してください。

<img src="_docs/img/weixin.png" width="200" />

## 💝 寄付

もしこのプロジェクトがお気に召しましたら、このプロジェクトの発展を支援するために[寄付](https://gopeed.com/docs/donate)をご検討ください！

## 👨‍💻 開発

Flutter アプリは `ui/flutter` にあります。Windows、macOS、Linux では Dart FFI を使い、Android と iOS ではプラットフォームチャネルと gomobile を使って Go コアを呼び出します。Flutter Web は Go の REST API を使います。ネイティブアプリでも外部連携用に REST API を有効にできます。

### 🌍 環境

1. Go 1.27.4
2. Flutter 3.41.6

### 📋 クローン

```bash
git clone git@github.com:GopeedLab/gopeed.git
```

### 🤝 コントリビュート

[CONTRIBUTING_ja-JP.md](CONTRIBUTING_ja-JP.md) をご参照ください

### 🏗️ ビルド

#### デスクトップ

まず、[flutter デスクトップ公式サイトドキュメント](https://docs.flutter.dev/development/platform-integration/desktop)に従って環境を設定し、自分で検索できる `cgo` 環境を用意します。

コマンド:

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

#### モバイル

先ほどと同じように、`cgo` 環境を準備し、`gomobile` をインストールする必要があります:

```bash
go install golang.org/x/mobile/cmd/gomobile@latest
go get golang.org/x/mobile/bind
gomobile init
```

コマンド:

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

#### Web

コマンド:

```bash
cd ui/flutter
flutter build web
cd ../../
rm -rf cmd/web/dist
cp -r ui/flutter/build/web cmd/web/dist
CGO_ENABLED=0 go build -tags nosqlite,web -ldflags="-s -w" -o bin/ github.com/GopeedLab/gopeed/cmd/web
```

## ❤️ 感謝

### コントリビューター

<a href="https://github.com/GopeedLab/gopeed/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=GopeedLab/gopeed" />
</a>

### JetBrains

[![goland](_docs/img/goland.svg)](https://www.jetbrains.com/?from=gopeed)

## ライセンス

[GPLv3](LICENSE)
