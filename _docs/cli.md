# Gopeed CLI guide

[简体中文](cli.zh-CN.md)

## Get the CLI

Look for `gopeed-cli-v<version>-<platform>-<arch>.zip` in [GitHub Releases](https://github.com/GopeedLab/gopeed/releases). Choose `linux`, `macos` or `windows` and your CPU architecture (`amd64` or `arm64`). On a Mac, use `macos-arm64` for Apple silicon or `macos-amd64` for Intel.

Unzip the archive and add the directory containing `gopeed` (`gopeed.exe` on Windows) to your `PATH`. Run `gopeed --help`, `gopeed resolve --help` or `gopeed host --help` for the flags each command supports.

## Read results in a script

```sh
gopeed resolve --format json https://www.rfc-editor.org/rfc/rfc9110.txt
gopeed -D ./downloads --format json --verbose https://www.rfc-editor.org/rfc/rfc9110.txt
```

With `--format json`, stdout contains one JSON object. Logs go to stderr. Add `--verbose` during a download to show progress on stderr as well.

- `resolve` returns the resource metadata without saving files.
- A successful download returns `status: "completed"` and a `files` array. Each entry includes the absolute `path` and the `size` in bytes. For files under the output directory, `relativePath` includes the actual saved name and any subdirectories, separated by `/` on every platform.
- A failed operation returns `{"status":"failed","error":"…"}` and exits with a nonzero status.

## Use a proxy

```sh
gopeed --proxy http://127.0.0.1:7890 https://www.rfc-editor.org/rfc/rfc9110.txt
```

Replace the address with your proxy URL. Gopeed uses the same proxy for resolution, extension fetches and downloads. Supported schemes are `http`, `https`, `socks5` and `socks5h`.

## Run a local extension

Point `--extension` at the directory containing `manifest.json` and use a URL the extension handles. The extension loads for that invocation. The download command saves all files the extension resolves in the same session.

```sh
gopeed resolve --extension ./my-extension https://example.com/page
gopeed --extension ./my-extension -D ./downloads https://example.com/page
```

- Use `--setting key=value` to override an extension setting. For a multi-select setting, pass a JSON array, such as `--setting 'languages=["en","ja"]'`.
- Use `--label key=value` to attach a label to a download or resolve request. Repeat either flag for more keys.
- If the extension needs a WebView, use `--webview-provider rpc` to connect to an external service. The default socket is `~/gopeed_webview.sock`. To specify another endpoint, set both `--webview-network` (`unix` or `tcp`) and `--webview-address`. Use `--webview-token` if the service requires a bearer token.

## Test an extension across requests

```sh
gopeed host --extension ./my-extension -D ./downloads
```

Start the host as a child process to keep previews and Blob URLs alive across requests. The parent writes one JSON request per line to stdin and reads one response per line from stdout. Closing stdin ends the session. Use `-D` to keep downloads after the host exits. See the [stdio host protocol](cli-stdio-host.md) for request examples, lazy file selection and cleanup.
