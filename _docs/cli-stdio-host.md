# Testing an extension over stdio

Start one child process for a test that needs to expand folders, change options or download files from the same preview.

```sh
gopeed ext host --stdio --extension ./my-extension -D ./downloads
```

The parent process sends UTF-8 JSON lines on stdin. Each line contains a REST client request with a `method`, an API `path` including any query string, and an optional JSON `data` value. The host dispatches requests in order through the same API service as Gopeed. It writes one `{code, msg, data}` result per line to stdout. Diagnostics go to stderr. There is no prompt, startup message or HTTP listener.

For example, a parent can send the following request, then read one line before sending the next request.

```json
{"method":"POST","path":"/api/v1/resolve?supportsLazyFiles=true","data":{"req":{"url":"https://example.org/album","extension":{"fallback":false}}}}
```

For a lazy result, keep the returned `data.previewId` and use the handles from `data.res.lazyFiles.items`. The following requests illustrate the sequence. Substitute the actual IDs before sending them.

```jsonl
{"method":"POST","path":"/api/v1/resolve/files","data":{"previewId":"PREVIEW","folderId":"FOLDER"}}
{"method":"POST","path":"/api/v1/resolve/selection","data":{"previewId":"PREVIEW","selection":{"folders":[{"folderId":"FOLDER","selected":true}]}}}
```

Continue the selection with `{previewId, cursor: nextCursor}` until the response omits `nextCursor`, including when a step returns no files. Submit the selected requests to `POST /api/v1/tasks/batch` and wait for completion before closing stdin. Release previews with `DELETE /api/v1/resolve/preview/{id}`. See the [file tree contract](extension-load-files.md).

- `--stdio` is required. The host accepts the existing proxy and WebView flags. Use `--extension` to load a local folder at startup and `--setting` to override settings. Send labels in each resolve request.
- A malformed request returns code `1002` and the next line can still be processed. Keep each request under 64 MiB. Startup failures, oversized lines and I/O failures terminate the host with a nonzero exit code.
- Closing stdin ends the session, releases resources and removes temporary state. Downloads in the default temporary directory are also removed. Use `-D` or an explicit task path to keep files.
- Only pass stdin to a trusted parent. It has access to the local Gopeed API, including extension installation and file operations, with the permissions of the CLI process.
