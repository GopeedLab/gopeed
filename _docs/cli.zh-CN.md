# Gopeed CLI 指南

[English](cli.md)

## 获取 CLI

在 [GitHub Releases](https://github.com/GopeedLab/gopeed/releases) 中找到 `gopeed-cli-v<版本>-<平台>-<架构>.zip`，按操作系统（`linux`、`macos` 或 `windows`）和处理器架构（`amd64` 或 `arm64`）选择。搭载 Apple 芯片的 Mac 选 `macos-arm64`，Intel Mac 选 `macos-amd64`。

解压后，将 `gopeed`（Windows 下为 `gopeed.exe`）所在目录加入 `PATH`。运行 `gopeed --help`、`gopeed resolve --help` 或 `gopeed host --help` 查看各命令支持的参数。

## 在脚本中读取结果

```sh
gopeed resolve --format json https://www.rfc-editor.org/rfc/rfc9110.txt
gopeed -D ./downloads --format json --verbose https://www.rfc-editor.org/rfc/rfc9110.txt
```

使用 `--format json` 时，标准输出只包含一个 JSON 对象，日志写入标准错误。下载时加上 `--verbose` 可以在标准错误查看实时进度。

- `resolve` 返回资源信息，不保存文件。
- 下载成功时，`status` 为 `"completed"`，`files` 数组列出每个文件的绝对路径 `path` 和字节数 `size`。输出目录内的文件还有 `relativePath` 字段，记录实际保存的子目录和文件名，各平台统一用 `/` 分隔。
- 操作失败时返回 `{"status":"failed","error":"…"}`，进程以非零状态退出。

## 使用代理

```sh
gopeed --proxy http://127.0.0.1:7890 https://www.rfc-editor.org/rfc/rfc9110.txt
```

将示例地址换成你的代理地址。资源解析、扩展的 fetch 请求和下载都会使用该代理。支持 `http`、`https`、`socks5` 和 `socks5h`。

## 加载本地扩展

将 `--extension` 指向包含 `manifest.json` 的目录，网址换成扩展支持的链接。扩展仅在本次调用中加载。下载命令会在同一会话中保存扩展解析出的所有文件。

```sh
gopeed resolve --extension ./my-extension https://example.com/page
gopeed --extension ./my-extension -D ./downloads https://example.com/page
```

- 用 `--setting key=value` 覆盖扩展设置。多选项使用 JSON 数组，例如 `--setting 'languages=["en","ja"]'`。
- 用 `--label key=value` 给下载或解析请求添加标签。设置和标签都可以重复传入。
- 扩展需要 WebView 时，用 `--webview-provider rpc` 连接外部服务。默认套接字为 `~/gopeed_webview.sock`。如需指定其他地址，请同时设置 `--webview-network`（`unix` 或 `tcp`）和 `--webview-address`。服务需要身份验证时，用 `--webview-token` 提供 Bearer 令牌。

## 在多次请求中测试扩展

```sh
gopeed host --extension ./my-extension -D ./downloads
```

测试程序可以启动 Host 子进程，在多次请求之间保留预览状态和 Blob URL。父进程向标准输入逐行写入 JSON 请求，并从标准输出逐行读取响应。关闭标准输入即可结束会话。用 `-D` 指定目录可以在 Host 退出后保留下载的文件。请求示例、按需加载文件和资源清理方式见 [stdio Host 协议](cli-stdio-host.md)。
