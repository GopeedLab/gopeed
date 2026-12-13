# 浏览器锚点、扩展下载选项与批量设置

**设计草案** · 以 B 站分 P 视频为首个验证场景。本期同时支持网页入口和 Gopeed 原生文件树。两端读取同一份扩展解析结果，按文件提交下载选项。这份 PR 收录协议、实测截图和设计原型，验证用的代码在各仓库的本地开发分支。

[浏览器体验](#浏览器体验) · [原生文件树](#原生文件树) · [锚点声明](#锚点声明) · [浏览器与内核通信](#浏览器与内核通信) · [Gopeed JS 与开发 Skill](#gopeed-js-与开发-skill) · [解析协议](#解析协议) · [批量规则](#批量和文件选择的规则) · [验证范围](#验证范围)

## 浏览器体验

以下截图来自未登录的 Chromium 和 [B 站视频页](https://www.bilibili.com/video/BV1BJ4m1e7g8/)。这次解析得到 42 个分 P，每个分 P 都能选择 360P、480P 或仅下载音频。

安装并启用 B 站扩展后，**Gopeed 图标和「下载视频」文字**一起出现在播放器下方的「稿件举报」左侧。悬停或键盘聚焦显示「由 哔哩哔哩 扩展提供支持」。浏览器扩展为现有 13 种语言提供整句翻译，原样插入扩展清单中的名称。点击后才调用解析程序。[查看视频页](img/extension-browser-bilibili-button.png)

![B 站视频工具栏的 Gopeed 图标及提供方提示](img/extension-browser-bilibili-hover.png)

**点击按钮后**，文件夹用浅底色标出，点文件夹名即可收起或展开。文件按层级缩进，每行显示封面和当前保存文件名。已勾选的文件在右侧显示「音视频 · 480P 标清」这样的选择摘要，点开就能编辑。初次打开时全部勾选，沿用各文件默认值。此时还没有创建任务。

![解析完成时，左下角显示已选 42 / 42](img/extension-browser-bilibili-list.png)

**只勾选前两集**，在文件夹行批量选 360P，再把第二集改成「仅下载音频」。第一集保留 360P 视频和音频，第二集不再参与画质选择，文件名变为 `.m4a`。左下角显示「已选 2 / 42」，点击「下载」才会创建任务。

![第一集展开了下载内容和画质，第二集仅下载音频](img/extension-browser-bilibili-parts.png)

**面板跟随浏览器扩展的主题设置**。选择明亮或暗黑时，面板使用对应的 Gopeed 配色。选择跟随系统时，面板随系统外观切换。切换主题无需重新解析，勾选、展开项、选项值和滚动位置都会保留。

![同一份选择切换到暗黑主题，第一集仍为 360P，第二集仍为仅音频](img/extension-browser-bilibili-dark.png)

每个文件只显示一个名称，默认用 `files[].name`。B 站扩展在解析时预先为画质和仅音频候选准备好保存名。切换选项时，浏览器和 Flutter 都能直接更新文件名，无需重新解析。

展开第二集，点击「下载内容」旁的弯箭头，可恢复默认的音视频模式并重新跟随批量画质。在文件夹里撤销批量画质会保留各行手动设置。点击「取消」或按 Esc 键关闭面板，不创建任务。选择只对本次下载生效。

- [窗口宽度为 390 像素时](img/extension-browser-bilibili-narrow.png)，摘要移到文件名下方，各选项纵向排列，底部始终保留已选数量和下载按钮。
- 直接打开带 `?p=27` 的视频地址时，面板省略文件夹行。[选择 360P](img/extension-browser-bilibili-quality.png) 后可切到 [仅下载音频](img/extension-browser-bilibili-audio.png)，画质随即隐藏。
- 两个扩展命中同一个位置时保留两个按钮。点击哪个就只调用哪个解析脚本。对比同一按钮的[中文提示](img/extension-browser-two-providers.png)和[英文提示](img/extension-browser-two-providers-en.png)，两者都保留名称 Alpha。

### 同时选择下载内容、动态范围和画质

下图是**本地测试数据**在实际 Chromium 扩展面板中的显示效果。上面的 B 站实页没有返回 HDR 轨道。这里给 B 站解析器传入含 HDR 的模拟轨道，把它生成的选项交给同一个面板渲染。

![桌面三项编辑，其他行分别选择 HDR 4K 和仅下载音频](img/extension-browser-options-hdr.png)

- **收起时**，单个简单选项直接显示下拉框。多字段只占一个入口，摘要使用当前启用的选项文案和已打开的开关名称。长摘要省略，悬停可读全文。自由输入的内容留在编辑区。
- **展开时**，编辑区占用文件信息下方的整行，按可用宽度排列，放不下就换行。[390 像素宽时纵向排列](img/extension-browser-options-hdr-narrow.png)。批量设置沿用同一布局。
- **选择联动**由扩展的 `enabledWhen` 声明。第一行能选普通画质，第二行的 HDR 轨道固定为 4K，第三行只需要音频。被隐藏的字段不参与请求。切回原模式会恢复本次编辑的值。

## 原生文件树

在 Gopeed 里直接粘贴同一条视频链接，普通 `onResolve` 也会返回分 P 和下载选项。文件夹行可以批量设置，文件行右侧可以单独调整。单个枚举直接显示下拉框，多个字段则显示选择摘要，点击打开[可滚动的设置面板](img/extension-native-bilibili-editor.png)。点「保存」才应用改动。

下图是 Flutter 文件树组件读取 B 站真实解析结果后的渲染截图。文件夹设为 360P，第 2 P 仅下载音频。只有勾选行显示设置，取消再勾选会恢复该行的选择。切换模式或画质时文件名同步变化，用户已手改的单文件名保持不变。

![Flutter 文件树中的批量画质和逐文件设置](img/extension-native-bilibili-desktop.png)

[查看 390 像素宽的文件树](img/extension-native-bilibili-mobile.png)。窄屏保留右侧操作，长文件名可以横向滚动。封面上的序号方便区分同名前缀的分 P。没有选项的解析结果沿用原来的文件树。使用 `rid` 和文件索引创建的任务继续走原有路径。

## 背景

这份方案解决两个相连的问题。扩展作者需要指定用户从网页的哪个位置发起下载，下载面板需要知道每个文件有哪些可选项。前者由扩展的 `manifest.json` 声明，后者由 `onResolve` 根据当前资源返回。B 站的可用画质取决于视频、分 P 和账号能访问的轨道，不能直接把全局设置里的画质列表当作本次候选。

最初的需求来自 [YouTube 需求 #22](https://github.com/monkeyWie/gopeed-extension-youtube/issues/22) 和 [YouTube 扩展 #23](https://github.com/monkeyWie/gopeed-extension-youtube/pull/23)。该扩展基于全局偏好生成主文件和附件，启动时选流。用户临时换画质、音轨或字幕时需要修改扩展设置并重新解析。[Gopeed #1720](https://github.com/GopeedLab/gopeed/pull/1720) 提供了相关媒体处理能力。

这里沿用每个扩展文件独立提供 `req` 的[任务创建路径](../ui/flutter/lib/features/tasks/application/pending_download.dart#L124)。从 Gopeed 客户端粘贴链接时继续走[普通解析](../pkg/download/downloader.go#L621)，从网页按钮发起时明确指定扩展和脚本。两者共用下文的文件选项与[批量创建协议](task-batch-api.md)。

## 锚点声明

### 视频工具栏

下面是 [B 站扩展](https://github.com/monkeyWie/gopeed-extension-bilibili) 的本地验证版本中与挂载和启动有关的 manifest 片段。入口放在对应 `onResolve` 脚本下，直接复用其 `match.urls`。扩展不声明 `anchors` 时，不会在网页上增加按钮。

```json
{
  "name": "bilibili",
  "author": "monkeyWie",
  "title": "哔哩哔哩",
  "scripts": [
    {
      "event": "onResolve",
      "match": { "urls": ["*://*.bilibili.com/video/*", "*://b23.tv/*"] },
      "entry": "dist/index.js",
      "anchors": [
        {
          "id": "video",
          "mounts": [
            { "selector": ":is(#arc_toolbar_report, .video-toolbar-container) .video-toolbar-right", "placement": "left" },
            { "selector": ".video-toolbar-container .video-toolbar-left", "placement": "right" }
          ],
          "title": "下载视频",
          "cookies": true
        }
      ]
    },
    {
      "event": "onStart",
      "match": { "labels": ["monkeyWie@bilibili"] },
      "entry": "dist/index.js"
    }
  ]
}
```

`anchors[].title` 是按钮上能直接看到的纯文本，扩展的 `title` 是提供方名称。浏览器扩展统一渲染图标、样式和悬停提示。示例里的 `match.labels` 属于已有的任务匹配规则，`onStart` 用它识别自己的任务。视频标识和分 P 等信息保存在 `req.labels`，选中的画质放在 `req.extensionOptions`，两者都不负责按钮显示。

### 同一个按钮适配两种布局

`mounts` 按优先级列出同一个按钮的候选位置。每条规则将 `selector` 与自己的 `placement` 配对。目标消失或隐藏时，浏览器尝试下一条。优先位置恢复时，按钮自动移回。切换位置不改变 `ctx.anchor.id`、按钮文字、下载目标的取法或 Cookie 声明。若希望两个入口同时出现，分别声明两个锚点，给它们不同的 `id`。

B 站视频页的左右两组操作都可见时，按钮使用**默认位置**。第一条规则用 `left` 把「下载视频」放在右侧操作组的左边，紧靠「稿件举报」。浮动定位保留了站点原有的子节点，避免干扰 B 站在初次加载时接管工具栏。

![B 站实际工具栏，下载视频按钮在稿件举报左边](img/extension-browser-bilibili-mount-primary.png)

为验证**备用位置**，我们在同一个视频页临时隐藏了右侧操作组。第二条规则用 `right` 把按钮放在左侧操作组的右边。恢复右侧操作组后，按钮回到上图位置。三个状态都只有一个「下载视频」按钮。

![在同一页临时隐藏右侧操作组，按钮跟随左侧操作组](img/extension-browser-bilibili-mount-fallback.png)

### 字段和位置

| 锚点字段 | 约定 |
| --- | --- |
| `id` | 必填，非空，在同一扩展的所有脚本中唯一。宿主以 `identity + anchorId` 定位解析脚本，脚本用 `ctx.anchor?.id` 区分同一网址上的不同动作。 |
| `urls`、`excludeUrls` | 可选的页面匹配与排除规则。`urls` 为空时继承脚本的 `match.urls`，排除优先。实际下载目标始终要通过脚本的 `match.urls`。 |
| `mounts` | 必填，至少一条。按数组顺序查找，只使用第一条有可见元素且能取得有效下载地址的规则。 |
| `mounts[].selector` | 单个 CSS 选择器。可用 `:is(...)` 合并位置和优先级相同的选择器。用 `video-card >>> .actions` 进入开放的 Shadow DOM 查找元素。 |
| `mounts[].placement` | 相对当前目标的位置，默认 `afterend`。可用值见下表。 |
| `mounts[].offset` | 可选的 `{ "x": 0, "y": 0 }`，单位为 CSS 像素，向右和向下为正。 |
| `mounts[].all` | 默认只取第一处有效匹配。设为 `true` 时，为当前规则匹配的每个有效元素各挂载一次，后续规则仍不生效。 |
| `source` | 省略时解析当前页面。提供时，从挂载元素出发依次执行可选的 `closest`、`selector`，最后读取 `attribute`。只接受 `href`、`src` 或 `data-*`，用页面基地址补全相对 URL。 |
| `cookies` | 可选布尔值，默认关闭。仅 `true` 允许该锚点在点击后请求适用的 Cookie。同一脚本下的其他按钮独立声明。 |
| `title` | 可选的按钮文字，紧跟 Gopeed 图标显示。留空时只显示图标，读屏名称使用本地化的「下载」。悬停或键盘聚焦时只显示提供方说明，名称取扩展清单顶层的 `title`。 |

| `placement` | 按钮在哪里 | 需要选择器 |
| --- | --- | --- |
| `beforebegin`、`afterend` | 在目标元素之前或之后插入同级元素，参与页面布局 | 是 |
| `afterbegin`、`beforeend` | 作为第一个或最后一个子元素插入，参与页面布局 | 是 |
| `left`、`right`、`top`、`bottom` | 浮在目标元素外侧，对齐相应边的中点 | 是 |
| `top-left`、`top-right`、`bottom-left`、`bottom-right` | 浮在目标元素内部的角落。省略选择器时固定到视口的对应角落 | 否 |

只有视口角落可以省略 `selector`。这条规则必须放在 `mounts` 最后，不能开启 `all`，所属锚点也不能声明 `source`。

浏览器扩展统一绘制 Gopeed 图标、提示和面板，动作与提供方以纯文本展示。下载扩展无需提供可在网页访问的图标。扩展作者只需声明挂载位置、下载目标和可选的动作文案。

### 列表和固定入口

以下两个锚点可以独立使用。第一个示范从列表卡片找到视频链接，第二个示范在视频页的视口右下角挂载。列表中的 CSS 类名是示例，接入时需按站点结构选择。

```json
[
  {
    "id": "card",
    "urls": ["https://www.bilibili.com/"],
    "mounts": [{ "selector": ".video-card .cover", "placement": "top-right", "all": true }],
    "source": {
      "closest": ".video-card",
      "selector": "a[href*='/video/']",
      "attribute": "href"
    }
  },
  {
    "id": "corner",
    "urls": ["*://*.bilibili.com/video/*"],
    "mounts": [{ "placement": "bottom-right", "offset": { "x": -8, "y": -8 } }]
  }
]
```

- **页面和目标分开匹配**，例如主页可以满足 `card.urls`，而卡片中的视频链接必须满足脚本的 `match.urls`。没有 `source` 时两个条件都作用于页面本身。只允许不带账号密码的 HTTP(S) 地址。匹配时忽略查询参数，交给解析器时保留完整地址，例如 `?p=27`。
- **页面节点与扩展界面分开**。选择器匹配网站已有的元素。浏览器扩展在相应位置放入宿主节点，按钮在宿主的闭合 Shadow DOM 中，解析面板有独立的闭合 Shadow DOM。选择器中的 `>>>` 只能进入网站开放的 Shadow DOM。
- **动态挂载**只在顶层文档中生效。初次扫描没有匹配节点时仍保持监听。`MutationObserver` 合并节点和属性变更，目标出现或变为可见时挂载，移除时清理，替换时按新节点重建。浮动按钮随滚动和尺寸变化更新。列表复用节点时在点击瞬间重新取链接。单页应用切换地址时卸载旧入口和面板，再匹配新路由。
- **多个提供方**在同一节点的同一位置共用容器，每个扩展的每个锚点拥有独立按钮。重扫 DOM 不增加重复按钮。任一扩展失效、禁用或卸载后，其他有效入口继续工作。

## 浏览器与内核通信

本机连接复用 [浏览器扩展 #121 的 Native Messaging v2 通道](https://github.com/GopeedLab/browser-extension/pull/121)，通过 Native Host 转发给已运行的 Gopeed。远程模式使用浏览器扩展当前选中的 HTTP 服务。两种连接调用相同的 API。下列 `/browser/*` 路由为本草案新增，`/tasks/batch` 沿用已有接口。

```mermaid
sequenceDiagram
    actor U as 用户
    participant C as 浏览器内容脚本
    participant B as 浏览器扩展后台
    participant H as Gopeed
    participant E as 用户选中的下载扩展
    B->>H: GET /api/v1/browser/anchors
    H-->>B: 已启用的锚点目录
    B->>B: 在浏览器内匹配页面地址
    B-->>C: 当前页面适用的规则
    C->>C: 找到 DOM 并显示 Gopeed 按钮
    U->>C: 点击某个提供方的按钮
    C->>B: 扩展标识、锚点 ID、解析目标、页面 UA
    B->>H: 刷新锚点目录
    H-->>B: 当前启用的锚点和声明
    B->>B: 校验消息与目标，仅为声明 cookies 的按钮读取 Cookie
    B->>H: POST /api/v1/browser/resolve
    H->>E: onResolve(ctx) 传入 req 和 anchor 对象
    E-->>H: ctx.res
    H-->>B: ResolveResult
    B-->>C: 文件名、相对路径、封面、大小、选项和默认值
    alt 用户确认
        U->>C: 选择文件与画质
        C->>B: 已选文件索引、批量值和单行选择
        B->>H: 刷新目录并核对连接与提供方
        B->>H: POST /api/v1/tasks/batch
        H-->>B: 已创建的任务 ID
        B-->>C: 创建结果
        H->>E: 启动时从 task.meta.req 读取本次选择
    else 用户放弃
        C->>B: 关闭预览并释放本次请求
    end
```

### 发现规则

`GET /api/v1/browser/anchors` 不带页面地址。返回值的 `data` 是按脚本展开的数组，每项仅包含 `identity`、`title`、`urls` 和 `anchors`。`urls` 取自该脚本的 `match.urls`。只列出已启用、已声明锚点的 `onResolve` 脚本。目录不包含脚本入口、本地路径、设置值、Cookie 或令牌。

浏览器后台按目标连接共享目录，原型正常缓存 30 秒。关闭浏览器接管、排除当前站点或目标服务不支持锚点时，页面不显示入口。本机模式要求桌面端已运行。发现阶段不唤醒桌面程序。浏览器只在用户点击后才把待解析的地址发送给 Gopeed。

### 定向解析

`POST /api/v1/browser/resolve` 的必填字段是 `identity`、`anchorId` 和 `url`。浏览器点击时还会传入 `header`。示例中的请求头值仅作说明。

```json
{
  "identity": "monkeyWie@bilibili",
  "anchorId": "video",
  "url": "https://www.bilibili.com/video/BV1BJ4m1e7g8/?p=27",
  "header": {
    "Cookie": "example=demo",
    "User-Agent": "ExampleBrowser/1.0"
  }
}
```

浏览器先检查扩展消息的发送方、顶层页面来源、目标连接、当前路由和目标地址。Gopeed 再从已安装扩展里定位 `identity` 和 `anchorId`，校验启用状态、事件和脚本的 URL 规则。只执行声明了该锚点的脚本。示例中 `onResolve(ctx)` 收到 `ctx.anchor` 为 `{ id: "video" }`。普通解析没有锚点，`ctx.anchor?.id` 为空。找不到对应脚本、没有文件或文件缺少独立请求时返回错误，避免把网页 HTML 当作下载结果。

**Cookie 按锚点声明**

- 用户点击后，浏览器后台重新获取当前连接的锚点目录，按 `identity + anchorId` 找到按钮。只有该锚点明确写了 `"cookies": true`，后台才按发起标签页和网页地址查询 Cookie。省略或写 `false` 时不查询、不发送，UA 照常传递。
- 只为同源、路径匹配的解析目标发送 Cookie。跨站链接、无法定位存储区、非本机明文 HTTP 服务都只发送页面的 `User-Agent`。本机原生通道、回环地址及用户选定的 HTTPS 服务可接收 Cookie。
- Gopeed 根据已安装的 manifest 再次检查。向未声明或已关闭 `cookies` 的锚点传入 Cookie 会在运行脚本前被拒绝。请求头只接受 `Cookie` 和 `User-Agent`，拒绝带换行或空字符的值。解析脚本从已有的 `ctx.req.extra.header` 读取。只有用户所选的扩展收到这份上下文。目录、按钮、预览数据和 `labels` 中都不放请求头。
- B 站扩展优先使用浏览器传来的请求头，没有时沿用扩展设置和 SDK 默认值。对 `bilibili.com` 视频页，扩展会把传入的完整适用 Cookie 字符串和 UA 复制到每个文件的 `req.extra.header`。确认创建后这两项随任务保存在所选 Gopeed 服务，启动和重试时用于向 B 站重新请求播放地址。媒体请求可使用该 UA，浏览器 Cookie 不转发给媒体 CDN 或缩略图请求。用户应只向可信的下载扩展和服务发送登录信息。

成功响应的 `data.res` 使用下文的[解析协议](#解析协议)。浏览器后台保存包含 `req` 的完整结果，向内容脚本只发送展示字段。每个预览属于发起它的文档和通信端口，页面拿不到可自由调用的 Gopeed API。关闭面板、端口断开或路由切换后丢弃预览，迟到的响应不能覆盖新面板。

### 确认下载

下例对应勾选两集的截图。`index` 是本次预览中从零开始的文件索引。批量选择 360P，编号为 `16`。第二集单独选择音频，后台据此省略该集的画质。

```json
{
  "batch": { "quality": 16 },
  "files": [
    { "index": 0, "overrides": {} },
    { "index": 1, "overrides": { "mode": "audio" } }
  ]
}
```

后台复核索引、选项类型和候选值，按每行规则计算最终请求。确认前重新检查目标连接、启用状态和锚点。切换服务器、停用扩展或预览失效时需要重新解析。后台使用原始 `req` 生成 `POST /api/v1/tasks/batch` 的 `reqs`，有名称的多文件资源按资源名分组。

同一预览只允许提交一次。`data.taskIds` 的数量少于请求数时提示部分创建，发送后断线且结果未知时提示先检查 Gopeed 的任务列表，避免自动重发。任务创建成功只表示已入队，媒体轨道校验和实际下载结果由任务状态反映。

<details>
<summary>早期客户端设计原型</summary>

当前 Flutter 实现见[原生文件树](#原生文件树)。

以下两张图为 Gopeed 客户端设计原型。桌面端在文件树上方为当前解析结果提供批量设置。在下面的例子中，批量选择了 720p。第一条跟随批量值，第二条保留用户手动设定的 1080p，第三条只有 480p。

![桌面解析面板显示批量画质、三条视频的封面和不同画质来源](img/extension-download-options-desktop.png)

窄窗口里，选项在展开的文件行内纵向排列。独立字幕和封面文件继续用复选框勾选。

![窄窗口中的单文件选项、封面和独立字幕与封面文件](img/extension-download-options-mobile.png)

</details>

## Gopeed JS 与开发 Skill

[Gopeed JS 2.0 草稿](https://github.com/GopeedLab/gopeed-js/pull/3) 中的 `gopeed-dev` 是扩展开发 Skill。本方案在该分支的本地工作区同步了扩展类型、REST 客户端、OpenAPI 和 Skill 示例。发布前需使用支持本方案的 SDK、内核和浏览器扩展。

| 使用方 | 接口和职责 |
| --- | --- |
| 扩展作者 | 在 `ExtensionScript.anchors` 声明 `BrowserAnchor`。在 `onResolve` 用 `ctx.anchor?.id` 区分入口。仅需判断网页来源时用 `if (ctx.anchor)`。 |
| 浏览器后台 | 调用 `getBrowserAnchors()` 获取目录，点击后调用 `resolveBrowserAnchor({ identity, anchorId: anchor.id, url, header })`。预览不占用普通解析的 `rid`。 |
| 两端文件树 | 从 `Resource.options` 和 `FileInfo.options` 读取 `DownloadSetting`。确认后交给 `createTaskBatch` 的独立请求包含最终的 `extensionOptions`。 |
| 开发 Skill | `skills/gopeed-dev/references/anchors.md` 提供同页两个按钮的完整示例，`references/rest.md` 说明客户端如何发现、解析和提交。 |

同一个脚本可以给同一网址提供「下载当前视频」和「下载合集」两个动作。下面的示例在粘贴链接时默认解析当前视频。两个解析函数由站点扩展实现。

```js
gopeed.events.onResolve(async (ctx) => {
  ctx.res = ctx.anchor?.id === 'series'
    ? await resolveSeries(ctx.req)
    : await resolveVideo(ctx.req)
})
```

## 解析协议

| 位置 | 类型 | 用途 |
| --- | --- | --- |
| `res.options` | `Setting[]`，可选 | 声明该解析结果有哪些批量设置。 |
| `res.files[].options` | `Setting[]`，可选 | 声明该文件有哪些设置以及真实可用值。文件须提供独立的 `req`。 |
| `res.files[].name` | `string`，必填 | 文件树显示的默认保存名。已勾选文件可使用当前生效的单选候选提供的 `fileName`。 |
| `res.files[].thumbnail` | `string`，可选 | 文件行的[封面预览](#封面预览)，可以用 HTTPS 地址或完整的图片 Data URL。 |
| `res.files[].req.extensionOptions` | `Record<string, string \| number \| boolean \| string[] \| number[]>`，可选 | 解析时携带默认选值，确认时携带最终选值。数组元素必须同类型，且不能重复。 |

复用扩展 manifest 里的 `Setting` 和 `Option` 定义。Go 在 `pkg/base` 定义共享类型，现有扩展类型通过别名引用。Flutter 复用 `Setting` 的序列化，单次解析的选择由 `PendingDownload` 单独保存，关闭预览后丢弃。 [现有 Setting 定义](../pkg/download/extension.go#L650) · [Flutter 设置组件](../ui/flutter/lib/features/extensions/presentation/widgets/extension_setting_field.dart#L8)

| Setting 字段 | 文件与批量设置的语义 |
| --- | --- |
| `name` | 在同一层唯一。批量和文件字段同名且 `type`、`multiple` 一致时参与匹配。扩展应让同名字段及候选值具有相同含义。 |
| `title`、`description` | 控件标题和可选说明。Gopeed 以纯文本渲染。 |
| `type` | 沿用 `string`、`number`、`boolean`。字符串或数字带 `options` 时显示下拉框，其余沿用文本框、数字框和布尔开关。 |
| `value` | 文件字段的初始值来自解析。批量字段省略 `value` 时显示「使用各文件默认值」。批量字段提供 `value` 时，打开面板即按批量规则应用。 |
| `required` | 仅对启用的字段检查。未填值缺省或为 `null`。空字符串和空数组视为空，`false` 和 `0` 是有效值。 |
| `options` | 字符串或数字的候选项沿用 `{ label, value }`，文件级单选候选可另带 `fileName`。值在字段内唯一，比较时保留 JSON 类型。 |
| `multiple` | 可选。为 `true` 时要求存在 `options`，`type` 为 `string` 或 `number`，`value` 与提交值都使用同类型、无重复的数组。 |
| `enabledWhen` | 可选，可设在文件字段或候选项上。结构为 `{ 字段名: [允许值] }`，只引用该文件中排在前面的单值字段。同一键满足一个值即可，多个键须同时满足。 |

扩展声明应保证字段名、候选值、默认值和依赖引用有效。宿主校验格式并报告无效声明，防止面板渲染或创建时误用非法值。对于未知的可选字段，可忽略该字段附加信息。对于无法解释的字段类型，客户端应显示不支持，并仅在已有有效默认值时允许直接创建。首版的 `enabledWhen` 适用于文件字段和文件候选项。批量候选的适用性由每行计算。

### 哪些选项会改变文件名

**文件名在点击「下载」前就能预览。** `onResolve` 返回各候选项的保存名字符串。选项改变时，浏览器和 Flutter 根据当前生效的候选就地更新文件树，确认时把预览名或用户手动修改的名字写入 `opts.name`。内核仍会按原有规则处理非法字符和重名。

`onStart` 在[任务开始运行时](../pkg/download/downloader.go#L2650)触发，排队的任务可能要等一段时间才进入这一步。扩展可以从 `task.meta.req.extensionOptions` 读取已提交的选项，更新下载地址。[任务视图](../pkg/download/extension.go#L803)中的 `opts` 是副本，直接给 `task.meta.opts.name` 赋值不会改动下载任务。

`fileName` 只对文件级字符串或数字单选的候选项生效。批量设置只传偏好值，每个文件从自己的候选中取保存名。多选、文本和数字输入框以及布尔开关本身都不指定文件名。

例如 `{ name: "embedSubtitles", title: "嵌入字幕", type: "boolean", value: false }` 直接提交 `true` 或 `false`，切换开关时沿用原名。若开关通过 `enabledWhen` 改变了另一个单选项的可用性，客户端会按当前生效的候选重新计算文件名。

当两种输出需要不同扩展名时，可以使用「音视频」和「仅下载音频」两个单选候选。下例中的 `mode` 就是这种用法。

### B 站分 P 的下载内容、画质与文件名

在 `onResolve` 中按分 P 获取实际可用的视频轨道，按画质编号去重。批量候选取所有分 P 的并集，各文件保留自己的候选和默认值。扩展用数字表示画质编号，用 `label` 显示给用户。以下是一个文件的返回片段，简化了文件名，省略了封面及刷新地址所需的部分标签。

```json
{
  "name": "课程(P1).480p.mp4",
  "options": [
    {
      "name": "mode",
      "title": "下载内容",
      "type": "string",
      "required": true,
      "value": "video",
      "options": [
        { "label": "音视频", "value": "video" },
        { "label": "仅下载音频", "value": "audio", "fileName": "课程(P1).m4a" }
      ]
    },
    {
      "name": "quality",
      "title": "画质",
      "type": "number",
      "required": true,
      "enabledWhen": { "mode": ["video"] },
      "value": 32,
      "options": [
        { "label": "480P 标清", "value": 32, "fileName": "课程(P1).480p.mp4" },
        { "label": "360P 流畅", "value": 16, "fileName": "课程(P1).360p.mp4" }
      ]
    }
  ],
  "req": {
    "url": "https://www.bilibili.com/video/BV1BJ4m1e7g8/",
    "rawUrl": "https://www.bilibili.com/video/BV1BJ4m1e7g8/",
    "labels": { "monkeyWie@bilibili": "1", "type": "merged", "p": "0" },
    "extensionOptions": { "mode": "video", "quality": 32 }
  }
}
```

选择 360P 后，预览和创建时的 `opts.name` 一起变成 `课程(P1).360p.mp4`，`req.extensionOptions.quality` 为数字 `16`。切换为仅音频后只提交 `{"mode":"audio"}`，输出 `课程(P1).m4a`。同一时刻应只让一个生效的候选控制文件名。没有候选指定 `fileName` 时沿用原名。

若当前分 P 有可下载的 HDR 轨道，扩展在 `mode` 后插入 `dynamicRange`，仅在视频模式显示。普通画质使用 `enabledWhen: { mode: ["video"], dynamicRange: ["standard"] }`。选择 HDR 后，候选给出实际分辨率和文件名，提交 `{"mode":"video","dynamicRange":"hdr"}`。这些字段名由 B 站扩展自定，客户端只处理条件和选值。

B 站扩展在两端都返回实际可选轨道。网页预览把 Blob 注册推迟到 `onStart`。普通解析保留可直接使用的默认 Blob 请求，兼容旧客户端。任务启动时重新检查实际轨道。仅音频直接读取音频流，音视频模式再调用合并。若已选画质或 HDR 轨道下线，任务提示重新选择。

### 播放列表的批量画质

下面的通用示例直接用分辨率表示画质。用户看到的标签保留 `p`。以下是扩展侧构造返回值的示意，`requests` 是扩展已经解析出的独立请求。`coverBase64` 是扩展对已取得的 WebP 缩略图字节做 Base64 编码后的字符串。

```js
const quality = (available, value) => ({
  name: 'quality', title: '分辨率', type: 'number', required: true,
  value, options: available.map(n => ({ label: `${n}p`, value: n })),
})

const file = (name, req, available, initial, thumbnail) => ({
  name, req: { ...req, extensionOptions: { quality: initial } },
  thumbnail, options: [quality(available, initial)],
})

ctx.res = {
  name: '山路周末',
  range: false,
  options: [quality([1080, 720, 480])],
  files: [
    file('01 清晨出发.mp4', requests[0], [1080, 720, 480], 1080,
      `data:image/webp;base64,${coverBase64}`),
    file('02 林间小径.mp4', requests[1], [1080, 720], 1080,
      'https://example.org/covers/02.jpg'),
    file('03 山顶日落.mp4', requests[2], [480], 480),
  ],
}
```

### 内嵌字幕与附件

单视频行可以提供 `audioTrack` 和 `embeddedSubtitle` 两个单选字段。`audioTrack` 的候选值使用稳定的轨道标识，标签显示语言和原声或配音。`embeddedSubtitle` 可以包含关闭、简体中文和英文，并用 `enabledWhen: { embedSubtitles: [true] }` 关联排在前面的 `boolean` 开关。假如用户要同时保存简体中文 SRT 和原始封面，扩展在 `files` 中分别提供 `视频.zh-Hans.srt` 和 `视频.cover.jpg`，用户可以单独勾选。

### 批量音轨偏好

批量设置可以声明 `audioPreference`，例如 `original` 或 `en-first`。逐文件的同名字段使用相同值语义，扩展为每条视频挑实际音轨。如果用户显式选择了一个具体的 `audioTrack`，扩展优先使用该轨道。`audioTrack` 的 ID 只需要在同一视频的候选集中稳定。一个视频的轨道 ID 可以继续用在它自己的选择、校验和重试中。

## 批量和文件选择的规则

1. 批量设置绑定一个 `ResolveResult`，当前只影响该结果中已勾选的文件。每个解析结果都有独立的批量设置。勾选变化后重新计算适用数量，刚勾选的文件按当前批量设置计算有效值。
2. 同一个字段按「显式的单行选值 → 适用的批量值 → 解析初始值」求值。按字段顺序求值，使下游条件能读取上游最终值。只有候选和值约束都满足的批量值才适用。多选批量值按整组匹配，避免悄悄少下用户选的字幕。
3. 如果已勾选文件中没有一项启用某个字段，批量面板隐藏该字段。浏览器在下拉框里显示适用数，分母为已勾选且声明匹配字段的文件数。只有一个批量字段时还显示实际跟随和单独覆盖的数量。在「播放列表的批量画质」示例中选 720p 后，适用 2/3，实际跟随 1 条，保留 1 条单行覆盖，剩下 1 条使用自己的 480p。
4. 行内提供「跟随批量设置」清除该字段的单行覆盖。清除批量值后，各行重新按单行值和解析初始值求值。对不适用的批量值，行内展示当前有效值及原因。
5. 字段因条件被禁用时从提交结果省略。字段仍启用但用户显式选中的值失效时，保留可见提示并要求重选或重置。仍然有效的选择继续生效。存在未解决的必填项或失效的显式选值时，阻止提交对应已勾选行。

## 任务创建、启动和重试

```mermaid
sequenceDiagram
    participant E as 扩展
    participant H as Gopeed
    participant C as 文件树或 API 调用方
    C->>H: resolve(req)
    H->>E: onResolve
    E-->>H: ctx.res
    H-->>C: files、批量设置、逐文件选项和默认 req
    C->>C: 选项变更时更新每个勾选文件的预览名
    C->>H: 确认后调用 createTask 或 createTaskBatch，逐文件传 req 和 opts.name
    H->>H: 校验选值结构并保存任务
    H->>E: onStart，读取 task.meta.req.extensionOptions
    E->>E: 验证实际可用轨道并按选值构建媒体流
    E-->>H: 更新任务的下载 URL
```

- **解析时**，扩展把打开面板时各行生效的默认值写入每个 `file.req.extensionOptions`，API 调用方可以直接提交返回的 `req`。若批量字段也声明了初始值，扩展按同一套批量和条件规则计算各行的请求默认值。
- **提交时**，浏览器后台或 Gopeed 客户端复制已勾选行的 `req`，将该行已启用字段的最终值写进独立的 `extensionOptions`。批量上下文、控件定义和缩略图仍留在解析结果。文件选择走现有 `createTaskBatch.reqs[].req`，普通 API 调用也可把同一个 `req` 传给 `createTask`。修改会影响文件体积的选项时清除旧大小估算，后续由实际下载元数据确定。
- **校验选值时**，浏览器、Go 和 Flutter 使用相同的类型和值规则。每个请求的 `extensionOptions` 序列化后最多 64 KiB，内核校验类型和大小。扩展用当前轨道和格式校验业务约束，错误通过现有 `onStart` 错误路径显示到任务。用户明确指定的音轨已下线时应返回可读错误。仍有效的选择按保存值执行。 [启动错误处理](../pkg/download/downloader.go#L2650)
- **选值随 `Request` 入库**。暂停后恢复、重试或应用重启都通过 `task.meta.req.extensionOptions` 读同一份快照。普通任务或旧任务省略该字段时，扩展继续读取原来的偏好和 labels。扩展可以在 `onStart` 中据此重建 Blob URL。
- **为兼容旧客户端**，扩展可以通过宿主能力检测决定是否提供可编辑选项，同时始终提供可消费的默认文件请求。没有选项的 Gopeed 客户端仍可拿默认 `req` 下载，已有 `rid` 创建继续按原协议传文件索引。MCP、CLI 和 REST 客户端都可以消费同一份逐文件选值，客户端的选值界面可按各自需求接入。

例如批量选择 720p，第二条手动保留 1080p 后，第一条任务可提交以下请求。第二条和第三条分别提交各自完整的请求，画质为 1080 和 480。

```json
{
  "req": {
    "url": "https://www.youtube.com/watch?v=example1",
    "extensionOptions": { "quality": 720 }
  },
  "opts": { "name": "01 清晨出发.mp4" }
}
```

示例省略了原请求里的身份标签等字段。调用方复制整个 `file.req` 后仅替换 `extensionOptions`，保留扩展匹配所需的标签、`rawUrl` 和请求参数。

扩展消费选值的示意。宿主保存原请求，扩展通过现有的 `onStart` 更新下载地址。

```js
gopeed.events.onStart(async ({ task }) => {
  const { labels, extensionOptions } = task.meta.req
  if (labels[gopeed.info.identity] !== '1' || labels.type !== 'merged') return

  const preferences = readSavedMediaPreferences(labels)
  const chosen = extensionOptions ?? {}
  const selection = validateAndApplyOverrides(preferences, chosen)
  await task.setUrl(await createDownloadURL(selection))
})
```

`readSavedMediaPreferences`、`validateAndApplyOverrides` 和 `createDownloadURL` 是扩展侧的示意函数。显式选择的轨道优先于语言偏好。验证和选流可以在创建 Blob 下载流时完成，下载失败应返回具体错误。JSON 中的布尔值和数组可直接消费。

## 封面预览

`files[].thumbnail` 是可选字符串。浏览器和原生文件树读取同一个值。

- **可直接显示的缩略图**用 HTTPS 地址，例如 `https://example.org/covers/02.jpg`。长列表优先用这种方式，避免在解析时下载和编码所有图片。
- **限制外链的缩略图**由有权读取图片的 Gopeed 下载扩展处理。扩展在 `onResolve` 里取得小图字节，按实际图片类型编码成完整的 Data URL。例如用 `base64-js` 的 `fromByteArray` 对 PNG 的 `Uint8Array` 编码，返回 `'data:image/png;base64,' + fromByteArray(bytes)`。客户端直接显示内嵌数据，无需再次向图片站点发请求。不要把下载请求头或凭据放进封面字段。
- **无法取得封面**时省略 `thumbnail`。客户端遇到图片加载失败时显示文件图标，文件仍可勾选和下载。客户端不会在图片加载失败后要求扩展重新解析。

内嵌图片支持 JPEG、PNG 和 WebP。**Gopeed 不限制单张封面或一次解析中全部封面的大小。** 内核检查 Base64 编码和图片类型，损坏的封面不影响文件下载。浏览器与 Flutter 不按字符串长度过滤图片。需要下载的封面原图可以作为独立文件列出。

内嵌封面会随整个文件列表传输。封面较多时，扩展可以改用 HTTPS 地址、提供较小的缩略图或省略 `thumbnail`。用户确认后只提交所选文件的下载请求和选项，封面数据留在预览中。

### 大响应传输

- **本机连接**使用 Native Messaging v2。完整响应超过 1 MiB 时，Host 按每片最多 512 KiB 原始字节拆分。Gopeed 不再限制单个 v2 响应的总字节数，也不限制同一连接上各请求合计缓存的字节数。后台校验分片、按请求重组，超时或断开时释放缓存。
- **浏览器后台到面板**也有单条消息大小限制。本机和 HTTP 两种连接都先从结果中提取预览字段，再分段传递大型预览。扩展开发者仍然返回原来的 `thumbnail` 字符串。
- **实际可用大小**取决于设备内存、运行时和超时设置。大响应可能导致界面卡顿、超时或内存不足。使用旧版 Host 或旧浏览器扩展时，原有传输限制仍可能生效。

## 验证范围

### 本地原型实测

使用未登录的独立 Chromium 配置，在 [B 站的 42 集公开视频](https://www.bilibili.com/video/BV1BJ4m1e7g8/) 上测试浏览器扩展、B 站扩展与 Gopeed 内核。测试覆盖了远程模式下的 HTTP 接口与本机 Native Messaging v2 两条路径。本机路径使用实际编译的 Native Host，桌面应用的 IPC 转发由隔离测试服务模拟。B 站网页截图来自实站，双扩展截图来自独立测试页。原生截图由 Flutter 组件测试渲染，输入来自普通解析接口，封面使用同一批返回地址下载的图片。完整桌面应用与 Firefox 实站尚未联调。

| 场景 | 观察结果 |
| --- | --- |
| 命中工具栏 | 显示 Gopeed 图标和「下载视频」文字，悬停提示「由 哔哩哔哩 扩展提供支持」。测试页切换中英文后，两个扩展的名称分别保持 Alpha 和 Bravo。 |
| 同一锚点切换位置 | 在 B 站实页临时隐藏右侧操作组，按钮移到左侧组的右边，恢复后回到原位。两处距目标均为 6 像素，全程仅有一个按钮。测试页还验证了切换为行内插入后点击仍调用同一个锚点。 |
| 解析整套视频 | 不带 `p` 参数的页面返回 42 个分 P。浏览器和普通解析均拿到每个分 P 的 480P、360P 候选。 |
| 切换主题 | 在系统外观与扩展设置相反时检查明亮和暗黑配色。面板打开时切回跟随系统，再切换系统外观，已选的两个分 P、单集设置、展开状态和滚动位置均保留。 |
| 文件名预览与保存 | 在创建任务前，浏览器文件树随选项切换显示 `.360p.mp4`、`.m4a` 和 `.480p.mp4`。另用本地 HTTP 测试文件验证，`onStart` 能读到 `mode: "audio"`。脚本给 `opts.name` 赋新值后，任务记录和磁盘文件仍保留创建时提交的名字。 |
| 封面显示与失败处理 | B 站实页解析出 42 个分 P，首屏前五张封面均通过 HTTPS 加载成功。Chromium 测试页同时展示 HTTPS 图片与扩展从测试图片字节编码的 PNG Data URL。模拟图片服务器返回 403 时，该行恢复文件图标，三项下载均完成。Flutter 组件测试覆盖字符串传递、内嵌图片和损坏的封面。 |
| [大响应与内嵌封面](img/extension-browser-large-preview.png) | 本地测试扩展给 65 个文件各附同一张 512 × 512 的 PNG，单张 787,362 字节。解析响应共 68,254,771 字节，约 65.1 MiB。Chromium 通过本机 v2 和 HTTP 分别收到 65 个完整的图片地址，首张封面成功解码。两次都只勾选一个文件，实际下载完成，创建请求中均无封面数据。 |
| 选择与取消 | 只勾选前两集，批量选 360P，第二集改为仅音频，再切回 480P 并撤销单集画质，恢复到 360P。关闭面板后没有创建任务。 |
| 仅下载音频 | Chromium 在实页选择第 27 P 的音频，经本地 v2 创建任务。请求只有 `mode: "audio"` 这一个选项。任务完成，M4A 文件共 6,073,261 字节，含一条 44.1 kHz 双声道 AAC 音轨，时长约 11 分 13 秒。 |
| HDR 联动 | 使用模拟轨道验证三字段布局、批量切换、HDR 轨道选择和失效处理。Chromium 在 320 和 390 像素宽时没有横向溢出。未验证真实 HDR 视频下载。 |
| 下载一个分 P | 从完整列表只勾选第 27 P，选择 360P，后台提交 `quality: 16`。任务状态为 `done`。本地媒体检查确认 MP4 为 576 × 360，时长约 11 分 13 秒，同时包含视频轨和音轨。 |
| 多扩展和动态页面 | 测试页验证了延迟出现、替换、移除后再插入、同位置两个提供方、按提供方解析、列表链接和路由切换清理。 |
| Cookie 和 UA | 同一测试页的两个扩展分别省略和开启 `cookies`，只有开启的按钮收到测试 Cookie，两者均收到 UA。内核测试覆盖未声明、显式关闭和客户端自行添加标志。B 站扩展测试覆盖解析与启动时的请求头、扩展设置回退和媒体 CDN 隔离。 |
| Flutter 文件树 | 320、390、700 和 1024 像素宽度下验证批量、逐行改画质、撤销覆盖、重新勾选和创建。另测多选、条件、必填校验、文件改名。 |
| 两端下载结果 | 将 Flutter 生成的单个第 27 P 批量请求提交到同一隔离内核。与网页入口同选 360P，两个 MP4 的 SHA-256 一致。 |
| Gopeed JS 和 Skill | 将 Skill 示例经 TypeScript 编译后安装到隔离内核。同一网址的两个按钮分别返回 1 和 2 个文件，普通解析返回 1 个。无效 ID 被拒绝。媒体地址替换为本地测试地址后，两项任务分别使用 360P 和 480P 完成。 |
| 兼容与异常 | 覆盖未启动时被动读取、切换目标、禁用扩展、重复文件索引、错误的选值类型和轨道不再可用。Firefox 已验证构建，实站截图与下载结果来自 Chromium。 |

### 实施与验收

| 组件 | 要交付的行为 | 验收重点 |
| --- | --- | --- |
| Gopeed 内核 | 校验 manifest，提供目录和定向解析接口，保存任务选择 | `id` 在扩展内唯一，锚点只能属于带 `match.urls` 的 `onResolve`。禁用扩展、非法地址和空解析结果均不建任务。单任务、批量、分组、恢复和重试均保留选值。 |
| JS SDK | 公开锚点、选项和请求类型，提供 `getBrowserAnchors()` 与 `resolveBrowserAnchor()` | 目录请求不带页面 URL，`mounts` 按顺序保留各自的选择器和位置，`cookies` 是锚点的可选布尔字段，扩展收到正确的 `ctx.anchor?.id`，省略新字段的旧扩展保持兼容。 |
| 浏览器扩展 | 复用当前连接，挂载统一入口，在隔离的面板中展示并提交选项 | 验证候选位置切换与恢复、多个提供方、延迟加载、滚动定位、节点替换、重复点击、预览断线和部分任务创建。补齐完整桌面 IPC 与 Firefox 实站联调。 |
| Gopeed 客户端 | 在原生文件树提供资源级和文件级选择、封面与创建校验 | 对照浏览器端检查适用计数、勾选变化、重置、条件失效、附件混排和窄窗口。 |
| 下载扩展 | B 站先验证单集、分 P、画质和合并。YouTube 后续验证播放列表、音轨、字幕与附件 | 仅列出可用候选或明确标为偏好。重试沿用已保存的选择，指定轨道消失时给出可读错误。 |

首版的批量作用域为一次解析结果。跨链接批量设置需要先定义跨扩展的字段兼容规则。MP4 与 MP3 互换、动态增减独立字幕等会改变文件集合的操作留给后续预览更新协议，届时需要约定文件身份、选中状态迁移和过期响应处理。
