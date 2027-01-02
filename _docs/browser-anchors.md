# Gopeed 扩展的网页下载入口与解析选项

## 背景与需求

### 1. 让浏览器扩展调用 Gopeed 扩展解析网页链接

浏览器扩展可以接管已经发起的文件下载。在视频播放页，用户通常还需要复制网页链接，切回 Gopeed，才能调用已安装的站点扩展解析视频。站点扩展应能声明匹配的页面和按钮位置，浏览器扩展据此显示下载入口。点击后，Gopeed 调用提供该入口的扩展解析链接，浏览器在当前页面展示文件列表。

### 2. 解析后批量设置下载选项，并按文件调整

每集支持的画质、字幕和音轨可能不同。用户应能在浏览器和 Gopeed 客户端按本次需求批量设置，再为某一集单独改选。确认之前可以预览文件名，确认后按各文件的选值创建任务，扩展的长期偏好保持不变。

声明网页入口的扩展要有自己的 `onResolve` 脚本，可以返回普通文件列表。没有网页入口的扩展仍能为粘贴链接的用户提供下载选项。

## B 站示例

在播放器下方点击「下载视频」，在文件夹行批量选择 360P，再打开第二集右侧的「仅下载音频」开关。确认前可以看到第一集的 `.360p.mp4` 和第二集的 `.m4a`。下图来自现有 Chromium 原型。新回调及预览接口仍在[设计评审](https://github.com/GopeedLab/gopeed/pull/1723)。

| 视频页的下载入口 | 文件树与选项 |
| --- | --- |
| ![下载视频和悬停提示](img/extension-browser-bilibili-hover.png) | ![第 1 P 选 360P，第 2 P 仅音频](img/extension-browser-bilibili-parts.png) |

[暗色文件树](img/extension-browser-bilibili-dark.png) · [第 27 P 切换为仅音频](img/extension-browser-bilibili-audio.png)

在 B 站 42 个分 P 的视频页，远程 HTTP 模式验证了批量画质、单行覆盖和恢复默认值。本机 Native Host v2 模式验证了第 27 P 的任务创建，保存名为 `.m4a`，最终选项只剩 `audioOnly: true`。测试服务暂停了队列，未下载媒体。

## 扩展开发 API

清单的 `settings` 和文件的 `options` 可以用同一套声明。字符串或数字字段提供候选和 `multiple: true` 后，用户可以在下拉菜单中连续勾选多项。数组保留原始类型，例如 `["zh", "en"]` 和 `[0, 2]`。扩展读取 `gopeed.settings` 并筛选当前文件支持的值作为默认项。确认后的文件选择只写入 `req.extension.options`。详见[长期设置与下载选项](https://github.com/GopeedLab/gopeed/blob/codex/extension-download-options-rfc/_docs/extension-download-options.md#长期设置与下载选项)。

### B 站视频页

网页入口位于清单顶层的 `browser.anchors`。页面规则与同一扩展的解析规则各自声明。以下是 B 站清单片段。

```json
{
  "name": "bilibili",
  "author": "monkeyWie",
  "title": "哔哩哔哩",
  "browser": {
    "anchors": [
      {
        "id": "video",
        "urls": ["*://*.bilibili.com/video/*", "*://b23.tv/*"],
        "title": "下载视频",
        "tooltip": "使用 Gopeed 下载视频",
        "style": "height: 32px; padding: 0 12px; border-radius: 8px; background-color: #00aeec; color: #fff; border: none; font-size: 14px; font-weight: 500; --icon-color: currentColor; --icon-size: 18px;",
        "cookies": true,
        "mounts": [
          { "selector": ":is(#arc_toolbar_report, .video-toolbar-container) .video-toolbar-right", "placement": "left" },
          { "selector": ".video-toolbar-container .video-toolbar-left", "placement": "right" }
        ]
      }
    ]
  },
  "scripts": [
    {
      "event": "onResolve",
      "match": { "urls": ["*://*.bilibili.com/video/*", "*://b23.tv/*"] },
      "entry": "dist/index.js"
    },
    {
      "event": "onStart",
      "match": { "labels": ["monkeyWie@bilibili"] },
      "entry": "dist/index.js"
    }
  ]
}
```

同一个按钮可以声明多个候选位置。B 站的「下载视频」优先浮在右侧操作组的左边。右侧操作组不可用时，按钮移到左侧操作组的右边。原位置恢复后，按钮自动移回。切换位置时，`id`、`title`、`source` 和 `cookies` 保持不变。需要同时显示两个入口时，请声明两个不同的锚点 ID。

鼠标悬停或键盘聚焦时显示「使用 Gopeed 下载视频」。页面初次渲染时，浮动定位能避免修改站点框架正在接管的子节点。多个扩展命中同一节点和位置时并排显示，每个按钮只调用所属扩展中匹配目标的 `onResolve` 脚本。图标、样式、交互由浏览器扩展统一提供，声明中无需图标路径。

### 锚点规则

| 字段 | 约定 |
| --- | --- |
| `id` | 必填，在本扩展的 `browser.anchors` 中唯一。浏览器点击时解析脚本可通过 `ctx.req.browser.anchor.id` 区分入口。 |
| `mounts` | 必填，至少一条。按数组顺序查找，只使用第一条有可见元素且能取得有效下载地址的规则。 |
| `mounts[].selector` | 单个 CSS 选择器。可用 `:is(...)` 合并位置和优先级相同的选择器。用 `video-card >>> .actions` 进入开放的 Shadow DOM 查找元素。 |
| `mounts[].showOn` | 默认 `always`。设为 `hover` 时必须指定 `selector`。悬停或聚焦目标及其子元素、按钮时显示，移出后短暂延迟隐藏，触屏等不能悬停的设备上常驻。每个目标独立生效，隐藏不触发下一条候选。 |
| `mounts[].placement` | 相对当前目标的位置，默认 `afterend`。可用值见下表。 |
| `mounts[].offset` | 可选的 `{ "x": 0, "y": 0 }`，单位为 CSS 像素，向右和向下为正。 |
| `mounts[].all` | 默认只取第一处有效匹配。设为 `true` 时，为当前规则匹配的每个有效元素各挂载一次，后续规则仍不生效。 |
| `style` | 可选 CSS 声明字符串，仅应用到当前按钮。支持宽高、间距、圆角、边框、纯色背景、文字颜色、字号和字重。省略时使用默认外观。 |
| `tooltip` | 可选的悬停和键盘聚焦提示，按纯文本显示。留空时使用本地化的提供方提示。 |
| `showIcon` | 默认 `true`。配合非空 `title` 设置为 `false` 可显示纯文字按钮。文字为空时保留图标。 |
| `title` | 紧跟 Gopeed 图标显示的纯文本。留空时只显示图标。 |
| `cookies` | 可选布尔值，默认关闭。只有当前锚点显式声明 `true`，浏览器才会在点击后查询适用的 Cookie。其他锚点不继承。 |
| `urls`、`excludeUrls` | `urls` 必填，声明挂载页，`excludeUrls` 可选，排除优先。解析目标需要命中该扩展自己的 `onResolve` 脚本的 `match.urls`。 |
| `source` | 省略时使用当前页面地址。声明后从目标元素出发，可先用 `closest` 向上找容器，再用 `selector` 找子元素，最后读 `attribute`。只接受 `href`、`src` 或 `data-*`。相对地址按页面的基地址解析。 |

| 挂载位置 | 行为 |
| --- | --- |
| `beforebegin`、`afterend` | 在节点前后插入同级元素，参与正常布局。 |
| `afterbegin`、`beforeend` | 插到节点内部的开头或末尾，参与正常布局。 |
| `left`、`right`、`top`、`bottom` | 在外侧相应边的中点浮动，跟随滚动和大小变化。 |
| `top-left`、`top-right`、`bottom-left`、`bottom-right` | 在元素内角浮动。省略 `selector` 时固定到视口角落。 |

### 按钮样式

用 `color`、`font-size`、`font-weight` 和 `letter-spacing`（0–4px）调整文字。`--icon-color: currentColor` 让图标跟随文字颜色，也可指定 `--icon-color: #fff` 等独立颜色。指定颜色后使用透明镂空的单色 Gopeed 图标，省略时保留原版配色。`--icon-size` 支持 12–64px，并受按钮可用空间限制。

`style` 只接受按钮的行内 CSS 声明。宽度 24–320px，高度 24–80px，内边距和间隔 0–24px，字号 10–24px，边框宽度 0–4px。圆角可用 px 或百分比。颜色支持十六进制、颜色名和常用 RGB、HSL 写法。忽略定位、外部资源、`!important` 和不支持的声明。可用 `"title": "下载", "showIcon": false` 显示纯文字。

### 挂载示例

只有视口角落可以省略 `selector`。这条规则必须放在 `mounts` 最后，不能开启 `all`，所属锚点也不能声明 `source`。

例如，以下规则能让列表页的每张卡片使用自己的视频地址。将它加入上例的 `browser.anchors` 数组即可，卡片的选择器需要与实际站点一致。

```json
{
  "id": "card",
  "urls": ["https://www.bilibili.com/"],
  "mounts": [{ "selector": ".bili-video-card__image", "placement": "top-left", "all": true, "showOn": "hover" }],
  "source": {
    "closest": ".bili-video-card",
    "selector": "a[href*='/video/']",
    "attribute": "href"
  }
}
```

页面和目标只支持不带账号密码的 HTTP(S) 地址。匹配沿用 Gopeed 的 URL 通配规则，`*.example.org` 包含裸域名，浏览器匹配时省略查询参数和片段，实际解析保留完整地址。列表行在点击时重新读取目标。浏览器只在顶层文档工作。目标属于网站，按钮和面板分别位于浏览器扩展创建的闭合 Shadow DOM 中。`MutationObserver` 监听元素出现、属性变化、替换和移除，按实际节点复用或清理按钮。单页应用切换地址后卸载旧入口和旧面板。

浏览器点击后，扩展在 `onResolve(ctx)` 里收到 `ctx.req.browser.anchor` 对象，当前只含 `id`。普通解析没有锚点，使用 `ctx.req.browser?.anchor?.id` 可兼容两种入口。调用方以 `req.extension.identity` 指定扩展，`req.browser.anchor.id` 区分同一扩展的不同操作。

锚点的 `title` 是按钮文字，扩展的 `title` 是提供方名称。已有的 `match.labels` 用于匹配任务，`req.labels` 保留扩展标记和分 P 等元数据。

### 解析选项与文件回调

`onResolve` 返回独立的文件请求。`file.options` 是完整字段。需要在下载前修改展示名、候选、可见字段、大小或封面时，把 `onOptionsChange` 放在文件上，manifest 无需增加事件。下面是只含普通画质和仅音频的示例。

```js
function makeFile(req) {
  const resolutions = { 32: '480p', 16: '360p' }
  return {
    name: 'P1.mp4', path: '', size: 0,
    req: { ...req, extension: { options: { audioOnly: false, quality: 32 } } },
    options: [
      { name: 'audioOnly', title: '仅下载音频', type: 'boolean', value: false },
      { name: 'quality', title: '画质', type: 'number', value: 32,
        options: [{ label: '480P 标清', value: 32 }, { label: '360P 流畅', value: 16 }] }
    ],
    onOptionsChange({ name, options, values }) {
      const base = name.replace(/\.mp4$/, '')
      if (values.audioOnly) {
        return { name: `${base}.m4a`, options: options.filter(o => o.name === 'audioOnly') }
      }
      return { name: `${base}.${resolutions[values.quality]}.mp4` }
    }
  }
}
```

- 首屏和用户改选时，内核传入原始 `name`、合并了当前值的完整 `options` 及按字段名读取的 `values`。返回 `options` 时用整个数组替换可见字段。省略时沿用本次输入，返回 `{}` 可恢复原名和当前选择。
- 单行手动值优先于支持的批量偏好，最后用文件默认值。忽略隐藏字段，切回原模式时恢复上次编辑。`false` 和 `0` 是有效选值。静态选项不需要回调。

- 可选的 `ctx.res.options` 声明批量字段，只有 `name`、`type`、`multiple` 一致的已勾选行参与匹配。批量候选显示适用数，单行手动选择优先，其次是可用的批量值，最后是该行默认值。
- `file.thumbnail` 是可选字符串。公开缩略图直接填 HTTPS 地址。站点限制外链且扩展已通过授权接口取得小图时，把图片字节编码为带 MIME 类型的 Data URL，例如 `data:image/webp;base64,${coverBase64}`。支持 JPEG、PNG 和 WebP。内嵌封面不设单张或合计大小上限。大批量 Base64 图片会增加传输时间和内存占用。扩展可以返回较小的缩略图、改用 HTTPS 地址或省略封面，文件仍可下载。
- `onStart` 从 `ctx.task.meta.req.extension.options` 读取当前任务保存的选择。B 站在这一步重新确认实际轨道并创建合并流，取消面板不会留下预览 Blob。已选画质下线时给出错误，扩展的长期设置不变。

## 浏览器与 Gopeed 的通信

以下接口在本开发分支提供，详见[预览更新协议](https://github.com/GopeedLab/gopeed/blob/codex/extension-download-options-rfc/_docs/extension-download-options.md#预览更新协议)。

1. 使用支持 [Native Host v2 的浏览器扩展](https://github.com/GopeedLab/browser-extension/pull/121) 连接本机 Gopeed，或使用已选中的远程服务器。Popup 的「站点增强」默认开启，独立于下载接管。关闭时移除按钮，排除的站点也不挂载。浏览器通过 `GET /api/v1/extensions` 按服务缓存已安装扩展的锚点，在本地匹配页面。访问页面时按需刷新，不会唤醒客户端。
2. 点击时直接唤醒未运行的本机客户端，重新获取列表并复核提供方和按钮。所有入口共用 `POST /api/v1/resolve`。`req.extension.identity` 限定参与解析的扩展，`req.extension.fallback` 决定扩展无结果时是否继续普通协议解析，默认 `true`。网页按钮调用 `client.resolve({ req: { url, extension: { identity, fallback: false }, browser: { anchor: { id } }, extra: { header } } })`。`req.url` 使用当前页或 `source` 提供的完整目标链接。浏览器检查实际页面和同源条件，Go 校验按钮与 Cookie 声明。未命中或没有可下载结果时接口返回业务错误，浏览器展示提示。`req.browser.anchor` 随文件请求保存。内核补齐文件请求缺少的锚点、扩展标识、回退策略和各个选项值，保留显式的 false、0 和空数组。请求头及标签由扩展按需填写。
3. 浏览器后台保留完整请求和临时 `previewId`，只把展示信息交给页面面板。修改选项时向 `POST /api/v1/resolve/options` 提交 `previewId`、`batch` 和受影响行的 `index`、`overrides`。内核保留原 JS 运行时并按行调用函数，面板只应用与当前编辑匹配的结果。静态列表可以在本地处理。
4. 用户确认后，后台校验目标、扩展状态、文件索引与当前结果。复制已勾选行的原始请求，写入 `req.extension.options` 和 `opts.name`，再调用[批量创建 API](task-batch-api.md)。只保存生效的选项，保留原始请求头、标签和 `rawUrl`。每个请求的 `extension.options` 最多 64 KiB。
5. 关闭面板或创建完成后，若持有预览标识，调用 `DELETE /api/v1/resolve/preview/{previewId}` 释放。服务端对意外断开提供过期清理。提交期间断线应先检查任务状态，避免重复创建。

**旧版浏览器扩展仍可接管普通下载。** 本机连接只有在首条消息带有 `_id` 且通过 `hello` 协商 `protocolVersion: 2` 后才切换到 v2。旧扩展直接发送不带 `_id` 的 `ping`、`create`，Host 按请求顺序逐条返回原格式的结果。远程下载继续使用 `POST /api/v1/tasks`。使用网页锚点和解析选项面板需要同时升级浏览器扩展和 Gopeed。

Native Host v2 按帧传输大响应，后台也会分片发送大型预览。Gopeed 不限制完整响应或同一连接上的累计缓存字节数。

## 请求头和原生文件树

点击后，后台按当前页面重新匹配按钮。只有命中按钮的 `cookies` 为布尔值 `true` 时，才从发起标签页所在的存储区读取适用于当前网页和同源目标的 Cookie。省略或设为 `false` 时不查询、不发送，UA 不受影响。内核按已安装的 manifest 校验该锚点，拒绝向未开启的锚点传入 Cookie。跨站目标、无法确认存储区和非本机明文 HTTP 服务只接收 UA。本机、回环地址和用户选中的 HTTPS 服务可收到 Cookie。Gopeed 仅接受 `Cookie` 和 `User-Agent`。扩展从 `ctx.req.extra.header` 获取它们。若需要在启动或重试时使用，扩展可显式保留在文件 `req.extra.header`，这些值将随任务保存。不要将它们写入标签、日志或预览，也不要转发给无关下载域名。

直接在 Gopeed 粘贴链接时，扩展也应返回相同的 `options`、`thumbnail` 和默认 `extension.options`。Flutter 文件树把批量设置放在资源行，各文件的设置放在勾选行。单选和多选都使用下拉框。选项列最多占 400 个逻辑像素，空间不足时点「+N」编辑其余选项，窄屏可从选值摘要进入。确认后只把勾选行的有效选值写入独立请求，保留手动改名。未声明选项的资源和按 `rid` 创建的任务继续走原有流程。

## 网页已选定文件时的交互

每次点击只请求一次解析。由锚点的 `mode` 决定下一步。

| 模式 | 首次解析后的行为 |
| --- | --- |
| `direct`（默认） | 按默认值批量创建全部文件，保留相对目录结构。必填项缺少有效值时退回文件树。 |
| `options` | 单文件在按钮附近显示选项。初始返回多个文件时显示文件树。在面板中开启弹幕等附加项不会切换到文件树。 |
| `picker` | 始终显示完整文件树。 |

![B 站单视频选项](img/anchor-video-options.png)
![B 站分 P 选择](img/anchor-video-parts.png)

### 采集勾选项

```json
{
  "id": "selected",
  "mode": "direct",
  "urls": ["https://example.org/drive/*"],
  "mounts": [{"selector": ".toolbar", "placement": "beforeend"}],
  "extract": {
    "items": {
      "scope": "document", "selector": ".row.selected", "all": true, "required": true,
      "fields": {
        "id": {"attribute": "data-id"},
        "name": {"selector": ".title", "text": true}
      }
    }
  },
  "labels": {"items": "{{items}}"}
}
```

`extract` 从当前挂载元素开始，嵌套字段从匹配行开始。设置 `scope: "document"` 从页面根元素开始。可先用 `closest` 向上查找，再用 `selector` 向下查找。每个取值规则在 `attribute`、`text`、`fields` 和 `index` 中四选一。`all` 收集数组。缺少必填值时禁用按钮，点击时重新采集。

按位置取值时，以下规则从挂载目标向上找到最近的 `.list`，按 DOM 顺序在匹配的行中找到目标本身或包含它的最近一行。第一行返回字符串 `"0"`，标题等未匹配的元素不计数。找不到时返回空字符串，若声明 `required` 则禁用按钮。必须同时提供 `closest` 和 `selector`，不能使用 `all: true` 或 `scope: "document"`。

```json
{
  "extract": { "position": { "closest": ".list", "selector": ":scope > .item", "index": true, "required": true } },
  "labels": { "row": "{{position}}" }
}
```

排序、分页或虚拟滚动可能让 DOM 序号偏离原始位置。有稳定 ID 时优先使用 ID。B 站右侧分 P 行用 `data-key` 生成 `req.labels.cid`，由扩展在当前 BV 的分 P 列表里核对。工具栏按钮仍解析全部分 P。

`labels` 支持常量和变量替换。数组与对象自动转成 JSON 字符串。Go 只接受该按钮声明的键，并核对固定值。沿用 URL 或标签名命中的规则，仍限定扩展身份。解析器从 `JSON.parse(ctx.req.labels.items)` 取回列表，在当前目录核对标识，无法获取标识时按唯一文件名查找。仅递归选中的目录。识别到页面选中数与可读行数不符时应停止，避免虚拟滚动导致遗漏。

解析超过一秒显示等待提示，成功或失败提示五秒。直接下载由后台提交，标签页断开后已开始的解析可继续，不保证浏览器进程退出后的执行。网页解析脚本默认超时五分钟，其他脚本仍为一分钟。
