# 从浏览器调用 Gopeed 扩展解析链接，按文件设置下载选项

## 背景与需求

### 1. 让浏览器扩展调用 Gopeed 扩展解析网页链接

Gopeed 的浏览器扩展可以接管浏览器发起的文件下载。打开 B 站视频页时，用户拿到的是播放页链接，还需要站点扩展解析出可下载的文件。即使已经在 Gopeed 里安装了 B 站扩展，用户通常仍要复制链接，切回 Gopeed 粘贴后才能调用它。

站点扩展在清单里声明支持的页面和按钮位置。用户启用扩展后，Gopeed 根据当前网页的完整路径找出适用的按钮。视频工具栏出现后，浏览器扩展在指定位置挂载「下载视频」按钮。用户点击后，Gopeed 调用提供该按钮的扩展解析链接，将文件列表返回浏览器。用户可以留在当前页面确认下载。

### 2. 解析后批量设置下载选项，并按文件调整

同一个链接可能解析出一整套课程，各集支持的画质、字幕和音轨也可能不同。用户平时偏好高清，这次却只想下载 42 集中的两集，第一集存成 360P 视频，第二集只留音频。只改扩展的全局设置，很难同时满足这两个要求。

站点扩展应能随解析结果返回每个文件的可选项。无论从网页发起解析，还是在 Gopeed 中粘贴链接，用户都能先批量设置，再按文件调整，并在下载前预览保存文件名。确认后才创建任务，恢复和重试沿用本次选择。用户还可以在扩展设置中保存常用的字幕和音轨组合，本次改选不会覆盖这些偏好。

**两项能力可以独立使用。** 提供网页按钮的扩展须有自己的 `onResolve`，它可以直接返回普通文件。没有网页入口的扩展也可以为客户端粘贴的链接提供下载选项。

下载选项的需求见 [YouTube 扩展议题 #22](https://github.com/monkeyWie/gopeed-extension-youtube/issues/22) 和 [YouTube 扩展 PR #23](https://github.com/monkeyWie/gopeed-extension-youtube/pull/23)，媒体处理背景见 [Gopeed #1720](https://github.com/GopeedLab/gopeed/pull/1720)。

[实测截图](#使用场景与实测截图) · [类型与流程](#api-类型与调用流程) · [请求继承与持久化](#请求继承与持久化) · [API 变更清单](#本期-api-变更清单) · [网页锚点](#锚点声明) · [解析选项](#解析协议) · [客户端 API](#客户端-api) · [内核与客户端实现](#内核与客户端实现) · [验证范围](#验证范围)

## 使用场景与实测截图

配套实现见 [浏览器扩展 #123](https://github.com/GopeedLab/browser-extension/pull/123)、[Gopeed JS 与开发 Skill #6](https://github.com/GopeedLab/gopeed-js/pull/6) 和 [B 站扩展 #15](https://github.com/monkeyWie/gopeed-extension-bilibili/pull/15)。目录懒加载由 [#1804](https://github.com/GopeedLab/gopeed/pull/1804) 单独跟进。

### 在 B 站视频页调用 Gopeed 的解析扩展

在未登录的 Chromium 中打开[视频第 1 P](https://www.bilibili.com/video/BV1BJ4m1e7g8?p=1)。播放器下方的按钮与同一行的工具使用灰色文字和图标，悬停时变蓝。下图使用实际挂载组件，文件树使用本机内核返回的真实预览数据在浏览器组件中回放。

![视频工具栏](img/extension-danmaku-btn.png)

表头与弹窗使用同一底色，细线分隔表头和文件行。文件列表顶部固定展开，第一层与全选框对齐，子目录可折叠。「下载弹幕」默认关闭。480P 约 29.76 MB，切换到 360P 约 25.53 MB，仅音频约 13.73 MB。估算只用已解析的轨道码率和时长，切换时无需查询媒体长度。

![单个分 P 的默认预览](img/extension-danmaku-picker.png)

打开开关会为每个分 P 增加独立的 XML 文件，关闭时移除。下载时才获取弹幕。扩展直接返回 HTTP 链接。Gopeed 依据响应头流式解压，本次得到 51,056 字节的 XML，可解析出 527 条弹幕。这里使用当前弹幕接口，不保证包含历史全集。

![弹幕与视频可独立勾选](img/extension-danmaku-dm.png)

以下多集和备用挂载场景保留之前的测试截图，按钮样式与大小展示以本节上方为准。

B 站首页只在悬停或聚焦某一张视频封面时显示左上角下载图标。相邻卡片保持原样。

![首页卡片悬停](img/extension-browser-bilibili-card.png)

点击「下载视频」后，Gopeed 调用哔哩哔哩扩展解析当前链接。这次返回了 42 个分 P，浏览器在原页面打开文件树。此时还没有创建任务。

![解析完成时，左下角显示已选 42 / 42](img/extension-browser-bilibili-list.png)

两个扩展命中同一个位置时保留两个按钮。用户可选择由哪个扩展解析。对比同一按钮的[中文提示](img/extension-browser-two-providers.png)和[英文提示](img/extension-browser-two-providers-en.png)，两者都保留名称 Alpha。

<details>
<summary>同一个按钮如何适配两种布局</summary>

B 站视频页的左右两组操作都可见时，「下载视频」紧靠「稿件举报」左侧。

![B 站实际工具栏，下载视频按钮在稿件举报左边](img/extension-browser-bilibili-mount-primary.png)

为验证备用位置，我们在同一视频页临时隐藏了右侧操作组。按钮移到左侧操作组的右边。恢复右侧操作组后，按钮回到原位，全程只显示一个。

![在同一页临时隐藏右侧操作组，按钮跟随左侧操作组](img/extension-browser-bilibili-mount-fallback.png)

</details>

### 在解析结果中选集、选画质和音频

每个分 P 都能选择 360P、480P 或仅下载音频。初次打开时全部勾选，沿用各文件默认值。点文件夹名可以收起或展开列表。每行显示封面和当前保存文件名，已勾选的文件右侧直接显示画质下拉框和「仅下载音频」开关。点击控件不会改变文件的勾选状态。

**只勾选前两集**，在文件夹行批量选 360P，再打开第二集右侧的「仅下载音频」开关。第一集保留 360P 视频和音频，第二集不再参与画质选择，文件名变为 `.m4a`。左下角显示「已选 2 / 42」，点击「下载」才会创建任务。

![第一集直接选择 360P，第二集打开仅下载音频开关](img/extension-browser-bilibili-parts.png)

悬停封面可放大查看。大图紧贴缩略图，优先在上方显示，空间不足时翻到下方，可以跨出弹窗边界。也可以点封面，或聚焦后按 Enter。预览不改变勾选，移开鼠标、滚动列表或按 Esc 会收起大图。

![在缩略图上方预览封面](img/extension-browser-bilibili-preview.png)

提交期间下载按钮显示进度。文件名在一行内按可用宽度显示，放不下时省略中间部分，悬停显示全名。提交结果在原有标题区域内居中显示，弹窗高度保持不变，保留文件树和本次选择，用户自行关闭。浏览器在成功后禁用下载，避免重复添加。明确未创建任何任务时，保留选项和勾选状态，可直接再点「下载」重试。部分成功或结果不确定时，先到 Gopeed 核对已添加的任务，再单独处理剩余文件。

本机任务全部创建成功后，点击「打开 Gopeed」显示主窗口并切到下载列表，单个任务和批量任务行为相同。远程任务不显示入口。成功和失败提示均在 5 秒后消失。左下角只保留已选数量和可计算的总大小。

浏览器扩展的 `client.app.show(route?)` 通过 Native Host 的 `show` 方法调用 Flutter `HostRpcService` 的本机 IPC 路径 `/show`。省略路由时仅显示并聚焦正在运行的主窗口。支持 `/`、`/tasks`、`/extensions` 和 `/settings`。文件树只允许发出 `showTasks`，后台固定指定 `/tasks`，由 Flutter 调用已有的 `navigation.showDownloadingTasks()`。此操作不注册公共 REST 接口，也不调用 URL 协议。

App 按批次提交。失败的批次保留选择，可在原弹窗重试。已经创建的批次不会再次提交。一个批次只要返回了任务 ID，App 就视为已提交。浏览器还会对比返回的任务数量，数量不足时提示用户核对。

以下两图使用真实解析结果和模拟提交响应，分别展示成功和可重试的失败状态。

![添加成功后的弹窗提示](img/extension-browser-bilibili-success.png)

![模拟创建失败时的弹窗提示](img/extension-browser-bilibili-failure.png)

**面板跟随浏览器扩展的主题设置**。选择明亮或暗黑时，面板使用对应的 Gopeed 配色。选择跟随系统时，面板随系统外观切换。切换主题无需重新解析，勾选、目录展开状态、选项值和滚动位置都会保留。

![同一份选择切换到暗黑主题，第一集仍为 360P，第二集仍为仅音频](img/extension-browser-bilibili-dark.png)

关闭第二集的开关，画质下拉框回到原位，恢复之前的画质。再次调整画质时直接选择目标值，单独修改的文件优先使用自己的选值。点击「取消」可关闭面板，不创建任务。有下拉菜单时，按 Esc 先收起菜单。

- [窗口宽度为 390 像素时](img/extension-browser-bilibili-narrow.png)，选项移到文件名下方并靠右排列。底部保留已选数量和下载按钮。
- 直接打开带 `?p=27` 的视频地址时，面板省略文件夹行。[选择 360P](img/extension-browser-bilibili-quality.png) 后可切到 [仅下载音频](img/extension-browser-bilibili-audio.png)，画质随即隐藏。

### 同时选择下载内容、动态范围和画质

下图是**本地测试数据**在实际 Chromium 扩展面板中的显示效果。上面的 B 站实页没有返回 HDR 轨道。这里给 B 站解析器传入含 HDR 的模拟轨道，把它生成的选项交给同一个面板渲染。

![桌面三项编辑，其他行分别选择 HDR 4K 和仅下载音频](img/extension-browser-options-hdr.png)

- **在文件名右侧直接操作。** 单选和多选都用下拉框，布尔值用开关，文本和数字用短输入框。点击控件不会改变文件的勾选状态。
- **给文件名留出空间。** 右侧选项区按控件内容占用宽度，最多占行宽的一半，上限为 400 像素。优先显示下拉框和开关，放不下的选项收进「+N」，数字表示剩余项数。文件夹行遵循同一规则。[390 像素宽的效果](img/extension-browser-options-hdr-narrow.png)。
- **切换选项时**，面板只展示当前可选的内容。第一行可选普通画质，第二行的 HDR 轨道固定为 4K，第三行只需音频。暂时隐藏的字段不参与提交，切回原模式时可恢复本次选择。

### 长期偏好和本次多选

扩展设置和本次下载共用下拉多选。用户可以连续勾选多项，点菜单外部收起，框内显示已选内容。收进「+N」的选项仍参与校验和提交。本例在扩展设置里选了**中文、英文**两种字幕和**原声、解说**两条音轨。下图来自 Flutter 设置页组件。示例扩展保存设置后，重启测试内核并重新打开，四个勾选都还在。

<img src="img/extension-native-settings-multiple.png" alt="示例扩展保存并重新打开的字幕、音轨多选与默认画质" width="360">

在浏览器的本次下载里，可以先批量选中文字幕，再为第一课加选英文。第一课提交 `["zh", "en"]`，第二课提交 `["zh"]`。两个数组只保存在各自任务中。下图来自本地示例扩展。

![浏览器展开字幕下拉框，第一课中英文双选，第二课只选中文](img/extension-browser-options-multiple.png)

第一课还有前缀和起始序号两项设置。点「+2」即可编辑这两项，文件行高度保持不变。收起菜单后，本次选择仍然保留。

文件大小保留在最右侧。选项按行内可用宽度显示，放不下的选项通过调节图标打开。切换选项后，文件名、大小和已选合计随预览结果更新，大小未知时不显示该文件的字节数。

![点击第一课右侧的调节图标，编辑前缀和起始序号](img/extension-browser-options-more.png)

[查看 320 像素宽的长文件名和六个选项](img/extension-browser-options-overflow-narrow.png)。行内保留一个下拉框，其余五项收进「+5」。

### 原生文件树

单视频直接显示文件，保留扩展返回的真实目录。长文件名在中间省略，保留开头和扩展名。悬停可查看全名，也可以横向拖动阅读原文。桌面端把「下载弹幕」放在「文件列表」标题右侧，画质和「仅下载音频」留在文件行。窄屏把全局选项放在标题下方，文件行空间不足时点击调节图标打开设置。

同时粘贴多个哔哩哔哩链接时，相同的全局选项只显示一次。切换开关后，App 分别更新每个链接的预览，保留各自的文件选择和单独设置。不同扩展通过标题区的下拉框切换。同一扩展的同名选项定义不兼容时，分组显示并加序号。

下面是 Flutter 组件使用本机保存的 B 站单视频解析数据渲染的截图。

![单视频的弹幕开关和文件行](img/extension-native-bilibili-desktop.png)

[查看 390 像素宽的文件树](img/extension-native-bilibili-mobile.png)

鼠标在封面上停留 220 毫秒或直接点击封面即可预览大图。预览优先显示在缩略图上方，空间不足时移到下方，可以超出文件树弹窗。移开鼠标、点击其他位置或滚动列表即可收起。预览不会改变文件的勾选状态。

![App 文件树悬停预览](img/extension-native-cover.png)

<details>
<summary>早期客户端设计原型</summary>

当前 Flutter 实现见[原生文件树](#原生文件树)。

以下两张图为 Gopeed 客户端设计原型。桌面端在文件树上方为当前解析结果提供批量设置。在下面的例子中，批量选择了 720p。第一条跟随批量值，第二条保留用户手动设定的 1080p，第三条只有 480p。

![桌面解析面板显示批量画质、三条视频的封面和不同画质来源](img/extension-download-options-desktop.png)

窄窗口里，选项在展开的文件行内纵向排列。独立字幕和封面文件继续用复选框勾选。

![窄窗口中的单文件选项、封面和独立字幕与封面文件](img/extension-download-options-mobile.png)

</details>

## 扩展开发 API

在 manifest 顶层的 `browser.anchors` 中声明网页入口，在同一扩展的 `scripts` 中提供 `onResolve`。扩展可以为浏览器与原生客户端返回同一份文件和选项。

### API 类型与调用流程

**浏览器和 Flutter 共用解析、预览和任务创建。** 浏览器多做两步，先按页面地址匹配按钮，再从点击位置取得待解析的链接。客户端粘贴链接可直接从第 2 步开始。

| 阶段 | 调用与类型 | 处理规则 |
| --- | --- | --- |
| 1. 匹配页面 | `matchBrowserAnchors({ url }) → MatchedAnchor[]` | Go 按 `browser.anchors[].urls` 和 `excludeUrls` 返回按钮声明与提供方。浏览器监听 DOM，按 `mounts` 挂载。此时不执行解析脚本。 |
| 2. 解析链接 | `resolve(CreateResolve) → ResolveResult` | Go 从 `req.extension` 读取调度参数，用目标 URL 匹配 `onResolve`。扩展从 `ctx.req` 读取同一份请求和可选的 `browser.anchor`。 |
| 3. 生成文件树 | 扩展的 `ResolveResource` → 客户端的 `Resource` | 扩展写入 `ctx.res`。若文件声明回调，Go 保留函数并计算首屏。客户端只收到可序列化的数据。浏览器后台只把展示字段交给面板。 |
| 4. 调整选项 | `{ previewId, batch, files: [{ index, overrides }] }` → 新资源、更新行或逐行错误 | 静态选项本地计算。全局选值变化时优先调用一次 `res.onOptionsChange`。其他情况按行处理。 |
| 5. 确认下载 | `createTaskBatch(CreateTaskBatch) → CreateTaskBatchResult` | 复制已选文件的 `file.req`，将选值写入 `req.extension.options`，保存名写入 `opts.name`。创建完成或放弃时释放预览。 |
| 6. 启动或重试 | `onStart({ task })` | 扩展从 `task.meta.req.extension.options` 读取任务选值，校验可用性并按需更新下载地址。任务可以在预览过期和服务重启后继续执行。 |

#### 解析请求与结果

Go 和 Flutter 沿用 `ResolveTask` 作为请求模型，JSON 结构与 TypeScript 的 `CreateResolve` 一致。详见[验证状态](#本次设计的验证状态)。

```ts
import type { DownloadValue, ReqExtra, RequestProxy, Resource } from '@gopeed/types'

interface CreateResolve {
  id?: string
  req: Request
}

interface Request {
  url: string
  rawUrl?: string
  extra?: ReqExtra | null
  labels?: Record<string, string>
  proxy?: RequestProxy
  skipVerifyCert?: boolean

  browser?: {
    anchor?: { id: string }
  }

  extension?: {
    identity?: string
    fallback?: boolean
    options?: Record<string, DownloadValue>
  }
}

interface ResolveResult {
  id: string
  res: Resource
  suggestedDownloadDir?: string
  previewId?: string
}
```

有全局选项时，`ResolveResult.extensionIdentity` 和 `extensionTitle` 标识提供选项的扩展。App 按标识分组，只向每个链接写入它声明的字段。旧内核未返回标识时各链接独立显示。这两个字段不写入任务请求，也不影响 `req.extension.identity` 的路由语义。

**`CreateResolve` 顶层只保留 `id` 和 `req`。** 网页来源放在 `req.browser`，扩展标识、回退策略和选值放在 `req.extension`。从 API 到 JS 事件使用相同的字段路径。`OnResolveContext` 仍以 `ctx.req` 接收请求，以 `ctx.res` 返回资源。

| 字段 | 解析时 | 创建任务后 |
| --- | --- | --- |
| `req.browser.anchor.id` | 对应清单 `browser.anchors[]` 中的动作 ID。普通粘贴可省略整个 `browser`。 | 保留入口信息，供后续事件识别来源。 |
| `req.extension.identity` | 限定参与解析的扩展。带锚点时必须指定其所属扩展。 | 保存调用方指定的标识。后续任务事件仍按现有规则匹配。 |
| `req.extension.fallback` | 扩展无结果时是否继续普通协议解析，默认 `true`。网页按钮传 `false`。 | 保留显式值，恢复或重试不会触发协议回退。 |
| `req.extension.options` | 首次解析通常省略。已有选值可供各文件使用，文件自行指定的同名选值优先。 | 每个任务保存该文件最终生效的选值，供启动和重试读取。 |

- **字段声明与选值。** `settings` 是长期偏好，`res.options` 和 `file.options` 描述本次可选项。`req.extension.options` 只存按字段名索引的值。`DownloadValue` 支持 `string | number | boolean | string[] | number[]`。单行手动值优先，其次是该文件支持的批量值，最后是文件默认值。最终文件名写入 `opts.name`。
- **标识按生命周期使用。** 顶层 `id` 支持取消解析。普通协议返回的非空 `ResolveResult.id` 可作为创建任务的 `rid`。带独立文件请求的扩展结果直接用 `file.req` 创建。只有动态结果需要 `previewId`，它与文件原始 `index` 一起定位回调，不能用作 `rid`。

#### 请求继承与持久化

扩展在 `onResolve` 中为每个文件构造 `file.req`，指定下载地址、标签和协议参数。**内核只从 `ctx.req` 补入缺少的锚点和扩展字段。** 这一步在扩展返回文件后、计算首屏预览前执行，沿用现有的 `rawUrl` 处理规则。

| 解析请求中的字段 | 独立文件请求的处理 |
| --- | --- |
| `browser.anchor` | 补入触发解析的锚点，和所属扩展的 `identity` 一起标识来源。 |
| `extension.identity`、`extension.fallback` | 按字段补入原请求已提供的值，保留显式的 `false`。 |
| `extension.options` | 按选项名补入缺少的值。文件自己给出的值优先，包括 `false`、`0` 和空数组。每个文件单独保存一份选值。 |
| `extra.header` | 由扩展在 `file.req` 中按需设置。内核不从网页请求复制或合并任何请求头，包括 Cookie 和 User-Agent。 |

例如，解析请求包含锚点 `video`、画质 `quality: 16` 和网页 Cookie。扩展为第 1 P 只返回 `req: { url: mediaUrl }`，补入锚点和画质后，文件请求仍然没有 Cookie。第 2 P 的 `file.req.extension.options` 已指定 `quality: 32`，就保留 32。两行都无需重复填写扩展标识和回退策略。

确认下载时，浏览器后台或 Flutter 复制所选文件的 `file.req`。对于可编辑选项，用该行最终生效的选值**整体替换** `req.extension.options`。此时不会再从解析请求补值，避免带回已隐藏的画质。任务保存完整的最终请求，取消预览不创建任务。

以 B 站第 2 P 切到「仅下载音频」为例，下面是 `POST /api/v1/tasks/batch` 中的一项。示例省略了文件标签和请求头。

```json
{
  "req": {
    "url": "https://www.bilibili.com/video/BV1BJ4m1e7g8/?p=2",
    "browser": { "anchor": { "id": "video" } },
    "extension": {
      "identity": "monkeyWie@bilibili",
      "fallback": false,
      "options": { "audioOnly": true }
    }
  },
  "opts": { "name": "课程(P2).m4a" }
}
```

任务恢复或重试时沿用已保存的请求。`onStart`、`onError` 和 `onDone` 通过 `task.meta.req` 读取这份上下文。调度参数仅在执行解析时生效。任务不保存 `previewId`、回调、选项声明或预览封面。

**请求头的保存范围。** 如果扩展在 `file.req.extra.header` 中写入 Cookie 或 UA，这些值会随任务保存。下载地址与网页来源不同时，扩展应按目标地址构造请求，避免直接复制 `ctx.req.extra`。历史锚点不能授权重新读取浏览器 Cookie。详见[请求头约定](#动态挂载与请求头)。

### 本期 API 变更清单

网页按钮和客户端调用同一个解析接口。下表列出三项新增接口和两项调整了请求参数的接口。

| HTTP 接口 | 变更 | 输入与结果 |
| --- | --- | --- |
| [`POST /api/v1/extensions/anchors/match`](#匹配当前页面) | 新增 | 只传页面 `url`。每个按钮一条 `{ identity, title, anchor }`，无匹配返回 `[]`。 |
| [`POST /api/v1/resolve`](#定向解析) | 调整 | 顶层结构不变。`req.extension.identity` 限定参与的扩展。`req.extension.fallback` 决定扩展无结果时是否继续用 HTTP 等协议解析，默认 `true`。网页按钮禁用回退并传入 `req.browser.anchor`。返回 `res`，有动态回调时另带 `previewId`。 |
| [`POST /api/v1/resolve/options`](#预览更新协议) | 新增 | 提交 `previewId`、`batch` 和受影响的 `files[{ index, overrides }]`。返回更新的文件行或逐行错误。 |
| [`DELETE /api/v1/resolve/preview/{previewId}`](#预览更新协议) | 新增 | 释放本次交互的回调和运行时引用，可以重复调用。 |
| [`PUT /api/v1/extensions/{identity}/settings`](#保存扩展偏好) | 调整 | 多选字段接受同类型字符串数组或数字数组，仍按字段名部分更新。 |

以下能力沿用现有接口，变化集中在传递的数据上。

| 位置 | 字段与行为 |
| --- | --- |
| [扩展清单](#锚点声明)、`GET /api/v1/extensions` 和 `GET /api/v1/extensions/{identity}` | 新增顶层 `browser.anchors[]`。安装与更新都校验挂载声明。扩展管理继续返回完整清单及设置。 |
| [扩展事件](#解析协议) | `onResolve` 可读 `ctx.req.browser?.anchor?.id` 和 `ctx.req.extension`。返回 `res.options`、`file.options`、`file.thumbnail`。文件只有一个 `name`。 |
| [文件回调](#文件选项回调) | `file.onOptionsChange({ req, file, options })` 可同步或异步更新当前行的 `name`、`options`、`size`、`thumbnail`。函数留在内核。 |
| [字段类型](#长期设置与下载选项) | `settings`、`res.options`、`file.options` 共用 `multiple`，支持字符串和数字下拉多选。 |
| [任务创建与读取](#请求继承与持久化) | `POST /api/v1/tasks` 和 `POST /api/v1/tasks/batch` 保存最终文件请求中的 `req.browser` 和 `req.extension`，含该文件的有效选值。保存名沿用 `opts.name`。 |
| [客户端与 SDK](#gopeed-js-与开发-skill) | JS 客户端增加 `matchBrowserAnchors()`，扩展 `resolve()` 的入参。浏览器和 Flutter 共用解析结果。CLI、MCP、JS 测试工具接受多选设置。 |
| [本机传输](#大响应传输) | Native Messaging v2 支持大响应分片，不设响应总量或封面大小上限。保留旧版普通下载接管。 |

普通解析的 `id`、用于创建任务的 `rid` 与动态预览的 `previewId` 各有用途。原有 `DELETE /api/v1/resolve/{id}` 继续取消或释放普通解析。无需新增扩展匹配、浏览器专用解析或任务确认接口。

### 扩展开发入口

| 扩展要做什么 | 写在哪里 |
| --- | --- |
| 在网页工具栏添加按钮 | 在 [`browser.anchors`](#锚点声明) 中声明页面与位置。通过 `ctx.req.browser?.anchor?.id` 识别用户点的入口。 |
| 保存常用的字幕语言或音轨 | 在清单 [`settings`](#长期设置与下载选项) 声明多选，扩展从 `gopeed.settings` 读取。 |
| 返回可选的格式、画质或字幕 | 在 [`file.options`](#解析协议) 中给出该文件支持的选项。允许批量设置时提供 `res.options`。 |
| 让文件名、封面、大小、候选或可见字段随选择变化 | 在同一个文件对象上声明 [`file.onOptionsChange`](#文件选项回调)。可以直接使用解析时取得的轨道。 |
| 下载、恢复或重试 | 在 [`onStart`](#启动时读取选择) 中读取 `task.meta.req.extension.options`，校验轨道并更新下载地址。 |

### 锚点声明

#### 视频工具栏

下面是 [B 站扩展](https://github.com/monkeyWie/gopeed-extension-bilibili) 的本地验证清单片段。`browser` 与 `scripts` 同级。`browser.anchors[].urls` 决定按钮出现在哪些页面，`scripts[].match.urls` 决定本扩展能解析哪些目标链接。两处使用相同的通配规则，各自声明。提供按钮的扩展至少要有一个声明了 URL 规则的 `onResolve` 脚本。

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

`browser.anchors[].title` 是按钮上能直接看到的纯文本，扩展的 `title` 是提供方名称。浏览器扩展统一渲染 Gopeed 图标和悬停提示。按钮可用 `style` 定制外观。例如 B 站工具栏使用 `"height: 32px; padding: 0 8px; border-radius: 4px; background-color: transparent; color: #61666d; border: none; box-shadow: none; gap: 6px; font-size: 14px; font-weight: 400; --hover-color: #00aeec; --icon-color: currentColor; --icon-size: 18px;"`。仅接受按钮外观相关的 CSS 声明，位置仍由 `mounts` 决定。省略样式或某项无效时沿用默认外观。

示例里的 `match.labels` 属于已有的任务匹配规则，`onStart` 用它识别自己的任务。视频标识和分 P 等信息保存在 `req.labels`，选中的画质放在 `req.extension.options`，两者都不负责按钮显示。

`mounts` 按优先级列出同一个按钮的候选位置。每条规则将 `selector` 与自己的 `placement` 配对。目标消失或隐藏时，浏览器尝试下一条。优先位置恢复时，按钮自动移回。切换位置不改变 `ctx.req.browser.anchor.id`、按钮文字、下载目标的取法或 Cookie 声明。若希望两个入口同时出现，分别声明两个锚点，给它们不同的 `id`。

#### 字段和位置

| 锚点字段 | 约定 |
| --- | --- |
| `id` | 必填，非空，在该扩展的 `browser.anchors` 内唯一。解析时宿主用 `req.extension.identity` 定位扩展，用 `req.browser.anchor.id` 核对该按钮的声明。脚本可用 `ctx.req.browser?.anchor?.id` 区分动作。 |
| `urls`、`excludeUrls` | `urls` 必填，至少一个页面匹配规则。`excludeUrls` 可选，排除优先。两者只用于页面匹配。 |
| `mounts` | 必填，至少一条。按数组顺序查找，只使用第一条有可见元素且能取得合法 HTTP(S) 地址的规则。 |
| `mounts[].selector` | 单个 CSS 选择器。可用 `:is(...)` 合并位置和优先级相同的选择器。用 `video-card >>> .actions` 进入开放的 Shadow DOM 查找元素。 |
| `mounts[].showOn` | 默认 `always`。设为 `hover` 时必须指定 `selector`。悬停或聚焦目标及其子元素、按钮时显示，移出后短暂延迟隐藏，触屏等不能悬停的设备上常驻。每个目标独立生效，隐藏不触发下一条候选。 |
| `mounts[].placement` | 相对当前目标的位置，默认 `afterend`。可用值见下表。 |
| `mounts[].offset` | 可选的 `{ "x": 0, "y": 0 }`，单位为 CSS 像素，向右和向下为正。 |
| `mounts[].all` | 默认只取第一处有效匹配。设为 `true` 时，为当前规则匹配的每个有效元素各挂载一次，后续规则仍不生效。 |
| `source` | 省略时解析当前页面。提供时，从挂载元素出发依次执行可选的 `closest`、`selector`，最后读取 `attribute`。只接受 `href`、`src` 或 `data-*`，用页面基地址补全相对 URL。 |
| `cookies` | 可选布尔值，默认关闭。仅 `true` 允许该锚点在点击后请求适用的 Cookie。同一扩展下的其他按钮独立声明。 |
| `style` | 可选的按钮 CSS 声明，见[支持的样式](browser-anchors.md#按钮样式)。 |
| `tooltip` | 可选的悬停和键盘聚焦提示，按纯文本显示。留空时使用本地化的提供方提示。 |
| `showIcon` | 默认 `true`。配合非空 `title` 设置为 `false` 可显示纯文字按钮。文字为空时保留图标。 |
| `title` | 可选的按钮文字，紧跟 Gopeed 图标显示。留空时只显示图标，读屏名称使用本地化的「下载」。 |

| `placement` | 按钮在哪里 | 需要选择器 |
| --- | --- | --- |
| `beforebegin`、`afterend` | 在目标元素之前或之后插入同级元素，参与页面布局 | 是 |
| `afterbegin`、`beforeend` | 作为第一个或最后一个子元素插入，参与页面布局 | 是 |
| `left`、`right`、`top`、`bottom` | 浮在目标元素外侧，对齐相应边的中点 | 是 |
| `top-left`、`top-right`、`bottom-left`、`bottom-right` | 浮在目标元素内部的角落。省略选择器时固定到视口的对应角落 | 否 |

只有视口角落可以省略 `selector`。这条规则必须放在 `mounts` 最后，不能开启 `all`，所属锚点也不能声明 `source`。

浏览器扩展统一绘制 Gopeed 图标、提示和面板，动作与提供方以纯文本展示。下载扩展无需提供可在网页访问的图标。扩展作者只需声明挂载位置、下载目标和可选的动作文案。

#### 列表和固定入口

以下两个锚点可以独立使用。第一个示范从列表卡片找到视频链接，第二个示范在视频页的视口右下角挂载。列表中的 CSS 类名是示例，接入时需按站点结构选择。

```json
[
  {
    "id": "card",
    "urls": ["https://www.bilibili.com/"],
    "mounts": [{ "selector": ".video-card .cover", "placement": "top-left", "all": true, "showOn": "hover" }],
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

- **页面和目标分开匹配**。例如首页满足 `card.urls` 时可以挂载按钮。点击后，卡片链接须命中该扩展自己的 `onResolve` 脚本。未声明 `source` 时，当前页面也是解析目标。只允许无账号密码的 HTTP(S) 地址。页面匹配省略查询参数和片段，解析保留完整地址，例如 `?p=27`。

同一个扩展可以给同一网址提供「下载当前视频」和「下载合集」两个动作。下面的示例在粘贴链接时默认解析当前视频。两个解析函数由站点扩展实现。

```js
gopeed.events.onResolve(async (ctx) => {
  ctx.res = ctx.req.browser?.anchor?.id === 'series'
    ? await resolveSeries(ctx.req)
    : await resolveVideo(ctx.req)
})
```

### 解析协议

`onResolve` 返回可独立下载的文件。简单选项只需 `file.options`。当文件名、可见字段或候选值取决于用户的组合选择时，扩展把 `onOptionsChange` 写在对应的文件对象上。函数可以直接引用这次解析取得的轨道，无需在 manifest 新增事件。

| 扩展返回的位置 | 用途 |
| --- | --- |
| `res.options` | 可选。声明全局开关和可批量修改的字段。 |
| `res.onOptionsChange` | 全局选值改变时执行一次，可返回部分资源，替换文件列表。 |
| `file.key` | 可选。文件在预览中的稳定标识。重命名、移动或同名文件应提供不同的 key。 |
| `file.sizeEstimated` | 估算值标为 true。浏览器与 App 将最新预览中的正数大小作为 HTTP 任务的 `opts.size` 传入，响应中的实际长度或正常下载结束后的文件大小优先。两者按相同格式展示，非正数留空，选中项大小不全时隐藏合计。 |
| `res.files[].name` | 原始文件名。每次计算都从这个名字开始。 |
| `res.files[].req` | 网页入口或带选项的文件须有独立请求。扩展指定文件地址和所需的请求头。内核按[继承规则](#请求继承与持久化)补入锚点和扩展字段。 |
| `res.files[].options` | 可选。该文件的完整字段、候选和初始值。 |
| `res.files[].onOptionsChange` | 可选。只在下载扩展中存在的文件级函数。内核在返回 JSON 前取出并保留引用。 |
| `res.files[].thumbnail` | 可选的 HTTPS 地址或完整的图片 Data URL。 |

选项沿用现有的[扩展设置类型](../pkg/download/extension.go#L650)。字段有稳定的 `name`、用于展示的 `title`、可选说明 `description` 和 `type`。`string` 和 `number` 可提供 `options: [{ label, value }]` 作为候选，`boolean` 表示开关。`multiple: true` 表示同类型的字符串或数字多选。字段名在同级唯一，候选值在字段内唯一。`value` 是初始选值，批量字段省略它表示沿用各文件默认值。只有当前展示的 `required` 字段需要非空值，`false` 和 `0` 均为有效值。

下面以视频和音频切换为例。假设扩展已经获得文件请求和两项设置，`audioOnly` 是布尔开关，`quality` 是画质。开关打开后，该行只显示开关，保存名切换到 `.m4a`。

```js
const file = {
  name: '课程.mp4', path: '', size: 0, req,
  options: [audioOnly, quality],
  onOptionsChange({ file: { name, options }, options: values }) {
    if (!values.audioOnly) return {}
    return {
      name: name.replace(/\.mp4$/, '.m4a'),
      options: options.filter(o => o.name === 'audioOnly')
    }
  }
}
```

把这个对象放进 `ctx.res.files` 即可。关掉开关时返回 `{}`，恢复原始文件名与当前画质。只需静态选项的扩展可以省略整个回调。

### 长期设置与下载选项

清单的 `settings`、解析结果的 `options` 和文件的 `options` 共用一套字段声明。多选由 `multiple: true` 和候选列表共同决定。默认省略 `multiple`，已有单选扩展无需改动。

| 字段声明 | 控件 | 选值示例 |
| --- | --- | --- |
| `type: "boolean"` | 开关 | `false` |
| `type: "string"` 或 `"number"` | 文本或数字输入框 | `"Course"`、`1` |
| 字符串或数字，带 `options` | 单选下拉框 | `"zh"`、`0` |
| 字符串或数字，带 `options` 和 `multiple: true` | 下拉多选框 | `["zh", "en"]`、`[0, 2]` |

例如，在 `manifest.json` 中声明字幕的长期偏好。

```json
{
  "settings": [{
    "name": "subs", "title": "字幕语言", "type": "string",
    "multiple": true, "value": ["zh", "en"],
    "options": [
      { "label": "中文", "value": "zh" },
      { "label": "英文", "value": "en" },
      { "label": "日文", "value": "ja" }
    ]
  }]
}
```

扩展在 `onResolve` 里读取偏好，只将当前视频有的字幕放进默认值。下面的函数接收这集可用的候选列表，返回一个可放进 `file.options` 的字段。没有字幕时省略整个字段。

```js
function subtitleOption(available) {
  const saved = gopeed.settings.subs
  const preferred = Array.isArray(saved) ? saved : []
  return {
    name: 'subs', title: '字幕', type: 'string', multiple: true,
    options: available,
    value: preferred.filter(lang => available.some(o => o.value === lang))
  }
}
```

- **保存偏好。** 更新 `settings` 后，后续解析从 `gopeed.settings.subs` 读到数组。扩展显式把它用作默认值。下载时只读 `task.meta.req.extension.options.subs`，修改本次选择不会回写长期设置。
- **校验。** 多选必须有候选，值为同类型且不重复的候选值数组，保留数字 `0`。可选项用 `[]` 清空，必填项在保存设置或确认下载时至少选一项。批量偏好未设置时沿用各文件默认值。布尔值保持单个开关。
- **兼容旧设置。** 单选升级为同类型多选时，仍可用的旧值转成单元素数组。更新候选时保留还可用的值。先前的选择全部失效、类型变化或改回单选时，采用新声明的默认值。

### 全局选项回调

在 `onResolve` 内声明初始资源。以下示例中 `video` 和 `chatXml` 是带独立请求与稳定 key 的文件。全局值只属于本次预览。

```js
ctx.res = {
  files: [video],
  options: [{ name: 'danmaku', title: '下载弹幕', type: 'boolean', value: false }],
  async onOptionsChange({ req, res, options }) {
    return { files: options.danmaku ? [video, chatXml] : [video] }
  }
}
```

`req` 是解析时的请求副本，`options.danmaku` 是最新选值，`res` 提供当前资源及已合并选值的文件字段。省略的资源属性沿用当前结果。返回 `files` 时给出完整的非空列表，允许增删、移动、换序和更换请求。全局回调负责整批预览，内核不会再逐行执行 JS。B 站示例在同一次调用中复用了各分 P 的本地轨道计算。

### 文件选项回调

以选择音频为例。用户选中「仅下载音频」后，同一行立即预览 `课程.m4a`，只保留「仅下载音频」开关。切回音视频后恢复先前选择的画质。修改选项无需重新解析网页，只有点击「下载」才创建任务。

```ts
import type { Request, DownloadSetting, DownloadValue, FileInfo, Resource } from '@gopeed/types'

export type OptionsChangeContext = {
  req: Request
  file: FileInfo & { options: DownloadSetting[] }
  options: Record<string, DownloadValue | null>
}

export type FilePreview = Partial<Pick<FileInfo, 'name' | 'options' | 'size' | 'sizeEstimated' | 'thumbnail'>>

export type ResolveFile = FileInfo & {
  onOptionsChange?: (ctx: OptionsChangeContext) => FilePreview | Promise<FilePreview>
}

type ResourcePreview = Partial<Omit<Resource, 'files' | 'size'>> & { files?: ResolveFile[] }
export type ResolveResource = Omit<Resource, 'files'> & {
  files: ResolveFile[]
  onOptionsChange?: (ctx: {
    req: Request
    res: Resource
    options: Record<string, DownloadValue | null>
  }) => ResourcePreview | Promise<ResourcePreview>
}
```

这是拟放在 `gopeed` 扩展 SDK 中的类型。`OnResolveContext.res` 使用 `ResolveResource`。`@gopeed/types` 中供 REST、浏览器和 Flutter 使用的 `FileInfo` 仍只包含可序列化数据。

#### 输入和返回值

- **首次打开**时，`onResolve` 完成后，Gopeed 用初始选值逐个调用文件上的 `onOptionsChange`，首屏直接展示计算结果。之后只重新计算选值受影响的文件。应用返回值本身不会再次触发回调。
- **每次输入**都是一份新副本。`req` 是文件请求，`file.name` 是原名，`file.options` 包含完整的原始字段，字段的 `value` 已合并默认值、批量设置和单行修改。`options` 是同一份选值按字段名生成的映射，方便扩展直接判断。暂时隐藏的字段保留其编辑值。
- **返回当前预览需要改变的属性**。省略 `name` 沿用原名，省略 `options` 沿用这次输入的完整字段。返回 `options` 时以整个数组为准，可筛选字段、调整顺序与候选值，`[]` 表示这一行当前没有可编辑项。每个字段的 `value` 表示这次应当生效的值。无需再返回一份选值映射。
- **同一个文件可以改变展示**。`size` 以字节计，大小未知可用 `0`。`thumbnail` 沿用[封面规则](#封面预览)。未提供新封面时沿用原图。文件名必须是单个有效的路径段。回调不能改写 `req`、路径、勾选状态或文件集合。用户手动编辑的名字优先于自动命名。
- **只提交生效值**。Gopeed 校验返回字段和候选，按当前字段的 `name` 与 `value` 生成 `req.extension.options`，省略隐藏和未填的字段。用户确认后，有效选值与展示名一起保存。回调异常、超时或返回非法值时保留上一次成功预览，标出出错行，等待重试、修改或取消勾选。

#### B 站分 P 的下载内容、画质与文件名

下面的 `makePart` 在 `onResolve` 里为每个分 P 调用一次。`req` 是扩展为该文件构造的下载请求，`tracks` 来自该分 P 已解析出的轨道，包含数字编号 `value`、显示文案 `label`、分辨率 `resolution` 和是否为 HDR 的标记 `hdr`。示例把文件名简化为 `课程(P1).mp4`，只展示本次选择相关的逻辑。

```js
function makePart(name, req, tracks) {
  const hdr = tracks.find(t => t.hdr)
  const standard = tracks.filter(t => !t.hdr)
  if (!tracks.length) throw new Error('没有可用的视频轨道')

  const options = [{
    name: 'audioOnly', title: '仅下载音频', type: 'boolean', required: true, value: false
  }]
  if (hdr) {
    options.push({
      name: 'dynamicRange', title: '动态范围', type: 'string', required: true,
      value: standard.length ? 'standard' : 'hdr',
      options: [
        ...(standard.length ? [{ label: '常规', value: 'standard' }] : []),
        { label: `HDR ${hdr.resolution}`, value: 'hdr' }
      ]
    })
  }
  if (standard.length) {
    options.push({
      name: 'quality', title: '画质', type: 'number', required: true,
      value: standard[0].value,
      options: standard.map(({ label, value }) => ({ label, value }))
    })
  }

  const defaults = Object.fromEntries(options.map(o => [o.name, o.value]))
  return {
    name, path: '', size: 0, options,
    req: { ...req, extension: { ...req.extension, options: defaults } },
    onOptionsChange({ file: { name, options }, options: values }) {
      const base = name.replace(/\.mp4$/, '')
      if (values.audioOnly) {
        return {
          name: `${base}.m4a`,
          options: options.filter(o => o.name === 'audioOnly')
        }
      }
      if (hdr && values.dynamicRange === 'hdr') {
        return {
          name: `${base}.${hdr.resolution}.HDR.mp4`,
          options: options.filter(o => o.name !== 'quality')
        }
      }
      const track = standard.find(t => t.value === values.quality)
      if (!track) throw new Error('请重新选择画质')
      return { name: `${base}.${track.resolution}.mp4` }
    }
  }
}
```

在 `ctx.res.files` 放入 `makePart` 的返回值。扩展可以按用户长期偏好把默认轨道排在第一位。只有当前分 P 存在 HDR 轨道时才提供动态范围，HDR 对应独立轨道。下表给出同一文件在不同选择下的结果。示例中的 4K HDR 轨道来自模拟数据。

| 操作 | 当前可见字段 | 文件名 | 提交的 `req.extension.options` |
| --- | --- | --- | --- |
| 选 360P | 动态范围、画质、仅下载音频 | `课程(P1).360p.mp4` | `{"audioOnly":false,"dynamicRange":"standard","quality":16}` |
| 切到 HDR | 动态范围、仅下载音频 | `课程(P1).4k.HDR.mp4` | `{"audioOnly":false,"dynamicRange":"hdr"}` |
| 切到仅音频 | 仅下载音频 | `课程(P1).m4a` | `{"audioOnly":true}` |
| 切回音视频并选常规 | 动态范围、画质、仅下载音频 | `课程(P1).360p.mp4` | `{"audioOnly":false,"dynamicRange":"standard","quality":16}` |

B 站实测视频没有 HDR 轨道，360P 的选值只有 `{"audioOnly":false,"quality":16}`。不同分 P 可以各自捕获自己的轨道列表。

### 其他选项示例

#### 播放列表的批量画质

这个静态示例只用 `file.options`，切换画质保留原名，全程无需预览回调。这里直接用分辨率表示画质。用户看到的标签保留 `p`。以下是扩展侧构造返回值的示意，`requests` 是扩展已经解析出的独立请求。`coverBase64` 是扩展对已取得的 WebP 缩略图字节做 Base64 编码后的字符串。

```js
const quality = (available, value) => ({
  name: 'quality', title: '分辨率', type: 'number', required: true,
  value, options: available.map(n => ({ label: `${n}p`, value: n })),
})

const file = (name, req, available, initial, thumbnail) => ({
  name,
  req: { ...req, extension: { ...req.extension, options: { quality: initial } } },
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

#### 内嵌字幕与附件

假设原始字段中包含 `embedSubtitles` 布尔开关和 `embeddedSubtitle` 字幕语言。下面的函数可作为文件的 `onOptionsChange` 属性。关掉开关后，选值里保留 `embedSubtitles: false`，省略字幕语言。再次开启时恢复上次选的语言。用户要单独下载的 SRT 和封面应在解析时分别返回文件，供用户独立勾选。

```js
function onOptionsChange({ file: { name, options }, options: values }) {
  if (!values.embedSubtitles) {
    return { options: options.filter(o => o.name !== 'embeddedSubtitle') }
  }
  return { name: name.replace(/\.mp4$/, '.sub.mp4') }
}
```

#### 批量音轨偏好

批量设置可以声明 `audioPreference`，例如 `original` 或 `en-first`。逐文件的同名字段使用相同值语义，扩展为每条视频挑实际音轨。如果用户显式选择了一个具体的 `audioTrack`，扩展优先使用该轨道。`audioTrack` 的 ID 只需要在同一视频的候选集中稳定。一个视频的轨道 ID 可以继续用在它自己的选择、校验和重试中。

### 封面预览

`files[].thumbnail` 是可选字符串。浏览器和原生文件树读取同一个值。

- **可直接显示的缩略图**用 HTTPS 地址，例如 `https://example.org/covers/02.jpg`。长列表优先用这种方式，避免在解析时下载和编码所有图片。
- **限制外链的缩略图**由有权读取图片的 Gopeed 下载扩展处理。扩展在 `onResolve` 里取得小图字节，按实际图片类型编码成完整的 Data URL。例如用 `base64-js` 的 `fromByteArray` 对 PNG 的 `Uint8Array` 编码，返回 `'data:image/png;base64,' + fromByteArray(bytes)`。客户端直接显示内嵌数据，无需再次向图片站点发请求。不要把下载请求头或凭据放进封面字段。
- **无法取得封面**时省略 `thumbnail`。客户端遇到图片加载失败时显示文件图标，文件仍可勾选和下载。客户端不会在图片加载失败后要求扩展重新解析。

内嵌图片支持 JPEG、PNG 和 WebP。**Gopeed 不限制单张封面或一次解析中全部封面的大小。** 内核检查 Base64 编码和图片类型，损坏的封面不影响文件下载。浏览器与 Flutter 不按字符串长度过滤图片。需要下载的封面原图可以作为独立文件列出。

内嵌封面会随整个文件列表传输。封面较多时，扩展可以改用 HTTPS 地址、提供较小的缩略图或省略 `thumbnail`。用户确认后只提交所选文件的下载请求和选项，封面数据留在预览中。

### 启动时读取选择

用户确认后，扩展可从 `task.meta.req.extension.options` 读取该任务的最终选择。举例来说，[媒体处理能力](https://github.com/GopeedLab/gopeed/pull/1720)使扩展可以按当前选择创建 Blob 下载流。B 站在网页路径中把 Blob 注册推迟到 `onStart`。普通解析仍提供默认可用的请求。指定的轨道下线时，应提示用户重新选择。

```js
gopeed.events.onStart(async ({ task }) => {
  const { labels, extension } = task.meta.req
  if (labels?.[gopeed.info.identity] !== '1' || labels.type !== 'merged') return

  const preferences = readSavedMediaPreferences(labels)
  const chosen = extension?.options ?? {}
  const selection = validateAndApplyOverrides(preferences, chosen)
  await task.meta.req.setUrl(await createDownloadURL(selection))
})
```

`readSavedMediaPreferences`、`validateAndApplyOverrides` 和 `createDownloadURL` 是扩展侧的示意函数。显式选择的轨道优先于语言偏好。验证和选流可以在创建 Blob 下载流时完成，下载失败应返回具体错误。JSON 中的布尔值和数组可直接消费。

### Gopeed JS 与开发 Skill

[Gopeed JS 2.0](https://github.com/GopeedLab/gopeed-js/pull/3) 提供扩展 SDK、REST 客户端和 `gopeed-dev` Skill。下表列出该设计需要对齐的内容。需同时检查目标内核和客户端是否支持文件回调。

| 使用方 | 接口和职责 |
| --- | --- |
| 扩展作者 | 在 `browser.anchors` 声明入口，用 `ctx.req.browser?.anchor?.id` 区分按钮。在 `onResolve` 返回的文件上按需声明 `onOptionsChange`，无需新增事件或匹配规则。 |
| 扩展 SDK | `gopeed` 的 `ResolveFile` 可持有函数。`@gopeed/types`、REST 和 OpenAPI 只描述可序列化的预览与请求。 |
| 浏览器后台 | `client.matchBrowserAnchors({ url })` 查找按钮。复核后[调用 `client.resolve({ req })`](#定向解析)，保留完整文件请求、预览标识和最后一次有效结果。 |
| 两端文件树 | 静态选项在本地处理。动态选择使用[同一个更新和释放接口](#预览更新协议)。按返回的字段渲染，确认时提交当前有效值。 |
| 开发 Skill | `skills/gopeed-dev/references/anchors.md` 区分静态和动态示例，`references/rest.md` 说明如何更新预览、提交和释放。 |

## 客户端 API

### 浏览器与内核通信

从网页发起下载时，Gopeed 只匹配该页面上的锚点，浏览器扩展负责查找元素和挂载按钮。浏览器与 Flutter 都调用 `POST /api/v1/resolve`，共用文件预览、提交和释放规则。

#### 匹配当前页面

`POST /api/v1/extensions/anchors/match` 只查找按钮，不执行扩展脚本。请求类型 `MatchBrowserAnchors` 只有一个必填字段 `url`。以 B 站视频页 `https://www.bilibili.com/video/BV1BJ4m1e7g8/?p=27` 为例，浏览器扩展发送以下请求体。

```json
{ "url": "https://www.bilibili.com/video/BV1BJ4m1e7g8/" }
```

Go 对已启用扩展的 `browser.anchors` 按页面 `urls` 和 `excludeUrls` 做匹配。每个命中的按钮返回一条记录，保留扩展顺序和清单顺序。没有命中时返回空数组。下面是视频页响应的 `data`。

```json
[
  {
    "identity": "monkeyWie@bilibili",
    "title": "哔哩哔哩",
    "anchor": {
      "id": "video",
      "title": "下载视频",
      "cookies": true,
      "mounts": [
        { "selector": ":is(#arc_toolbar_report, .video-toolbar-container) .video-toolbar-right", "placement": "left" },
        { "selector": ".video-toolbar-container .video-toolbar-left", "placement": "right" }
      ]
    }
  }
]
```

`client.matchBrowserAnchors({ url })` 返回 `Promise<MatchedAnchor[]>`。`identity` 和 `title` 表示提供按钮的扩展，`anchor` 含 `id`、`mounts` 和可选的 `title`、`source`、`cookies`。URL 规则、脚本入口、设置和安装路径留在服务端。扩展管理仍使用 `GET /api/v1/extensions` 和 `client.getExtensions(): Promise<Extension[]>`。

**哪些信息会在点击前发送？** 浏览器先检查顶层文档、接管开关和站点排除列表。通过检查后，后台只发送 HTTP(S) 地址的协议、主机、端口和完整路径，去掉查询参数和片段，不附带网页 Cookie 或页面 UA。远程模式下，即使没有命中按钮，所选服务也会收到这些路径。路径本身可能含有私人信息。

浏览器后台只对同一连接、同一来源和路径复用匹配结果，缓存 30 秒。切换站点或路径会重新匹配。桌面端未运行时不唤醒。不支持该接口时不挂载按钮，也不读取扩展管理列表。

**点击时重新匹配。** 后台仍然只用原页面的来源和路径查找按钮，确认当前扩展及锚点依然有效。声明 `source` 时，浏览器从点击的那一行重新读取目标链接。只有在解析时才发送该链接。

#### 定向解析

普通粘贴、指定扩展和点击网页按钮共用 `POST /api/v1/resolve`。JS 客户端调用 `client.resolve({ req })`，如需支持取消则附带顶层 `id`。

- `req.extension.identity` 限定哪些扩展可以参与解析。省略时，Gopeed 按原有顺序运行所有匹配的扩展。指定后，只在该扩展内按清单顺序运行命中目标的 `onResolve` 脚本。
- `req.extension.fallback` 是可选布尔值，默认 `true`。**回退只指转交给 HTTP 等普通协议解析器。** 当扩展未命中或没有返回可下载内容时，`true` 允许继续普通解析，`false` 直接返回业务错误。它不改变扩展的选择或执行顺序。Go 需要区分省略与显式 `false`，可用 `*bool` 表达该字段。
- `req.browser.anchor` 标识网页入口。传入锚点时必须在 `req.extension.identity` 指定所属扩展。SDK 和内核均校验这一约束。扩展通过 `ctx.req.browser?.anchor?.id` 读取动作 ID。

| `req.extension` 的取值 | 执行的扩展 | 扩展没有结果时 |
| --- | --- | --- |
| 省略或 `{}` | 所有命中的扩展 | 继续普通协议解析，保持旧行为 |
| `{ identity }` | 仅指定的扩展 | 继续普通协议解析 |
| `{ fallback: false }` | 所有命中的扩展 | 返回业务错误 |
| `{ identity, fallback: false }` | 仅指定的扩展 | 返回业务错误。网页按钮使用这一行 |

例如，A 和 B 都能解析同一链接。将 `req.extension.identity` 设为 `"A"` 后，如果 A 返回空结果，`fallback: true` 会让 Gopeed 尝试普通协议解析，`fallback: false` 会让接口直接报错。两种情况下都不会再调用 B。

**网页按钮固定将 `req.extension.fallback` 设为 `false`。** 在 B 站视频页点击「下载视频」时，浏览器后台提交以下请求。请求头仅作示例。

```json
{
  "req": {
    "url": "https://www.bilibili.com/video/BV1BJ4m1e7g8/?p=27",
    "browser": { "anchor": { "id": "video" } },
    "extension": { "identity": "monkeyWie@bilibili", "fallback": false },
    "extra": { "header": { "User-Agent": "ExampleBrowser/1.0", "Cookie": "example=demo" } }
  }
}
```

**在首页卡片下载视频时**，浏览器后台先复核实际页面、按钮、目标链接和 Cookie 的同源条件，再将 [卡片按钮](#列表和固定入口)的 `source` 提取到的链接放入 `req.url`。解析请求只携带目标地址。示例中的卡片未声明 Cookie。

```json
{
  "req": {
    "url": "https://www.bilibili.com/video/BV1BJ4m1e7g8/?p=27",
    "browser": { "anchor": { "id": "card" } },
    "extension": { "identity": "monkeyWie@bilibili", "fallback": false },
    "extra": { "header": { "User-Agent": "ExampleBrowser/1.0" } }
  }
}
```

Go 核对扩展启用状态、锚点归属和 Cookie 声明。目标链接仍须匹配该扩展的 `onResolve` 规则。多个脚本共享请求和结果，后续脚本未改写时保留前面的结果。内核按[请求继承规则](#请求继承与持久化)将锚点、扩展标识、回退策略和缺少的选值补入各文件请求。

指定扩展不存在、已停用、锚点无效或扩展明确返回业务错误时，接口直接报错。仅在扩展无结果且允许回退时，Gopeed 才尝试普通协议解析，成功后沿用原有的资源 `id`。若其他客户端携带 `req.browser.anchor` 并允许回退，普通协议请求只使用目标 URL，不向目标站发送浏览器提供的 Cookie 和 User-Agent。

网页按钮将 `req.extension.fallback` 设为 `false`。扩展未命中或返回空结果时，Gopeed 在启动协议解析前返回业务错误，浏览器显示错误并停止创建任务，避免把网页当作文件。下面是此时的 HTTP 200 响应。

```json
{ "code": 1000, "msg": "no extension returned downloadable files", "data": null }
```

成功响应的 `data.res` 使用上文的[解析协议](#解析协议)。浏览器后台保存包含 `req` 的完整结果，向内容脚本只发送展示字段。每个预览属于发起它的文档和通信端口，页面拿不到可自由调用的 Gopeed API。关闭面板、端口断开或路由切换后丢弃预览，迟到的响应不能覆盖新面板。

### 预览更新协议

浏览器后台走本机 v2 或远程 HTTP，Flutter 调用同一套 Gopeed API。静态列表在客户端直接处理。动态选项一次修改最多发一次预览请求，客户端只交换数据。

| 时机 | 交换的数据 |
| --- | --- |
| 首次解析 | `POST /api/v1/resolve` 返回 `data.res`。有文件回调时，内核在 `data` 中另给一个临时 `previewId`。`res.files` 已包含首屏有效字段、文件名和可用的默认请求。 |
| 修改选项 | `POST /api/v1/resolve/options` 携带 `previewId`、当前的 `batch` 和受影响行的 `index`、`overrides`。`batch` 和每行的 `overrides` 都是完整的当前选择，清除某项时省略相应键。一次批量操作合并发送。 |
| 结束预览 | 确认创建完成、取消或关闭面板时调用 `DELETE /api/v1/resolve/preview/{previewId}`。重复释放无副作用。服务端也应在过期或扩展停用时释放。 |

例如第一集沿用批量选定的 360P，用户把第二集切到仅音频。这一次只需发送第二集。`index` 是原始文件序号，从零开始，排序、筛选和折叠不会改变它。

```json
{
  "previewId": "p1",
  "batch": { "quality": 16 },
  "files": [
    { "index": 1, "overrides": { "audioOnly": true } }
  ]
}
```

内核校验会话归属、扩展状态、文件索引和选值，按[批量规则](#批量和文件选择的规则)合并输入，调用该文件的 `onOptionsChange`。下面是响应的 `data`。客户端用返回的行替换该文件的展示状态，不必再执行站点逻辑。

```json
{
  "files": [{
    "index": 1,
    "name": "课程(P2).m4a",
    "size": 0,
    "options": [{
      "name": "audioOnly",
      "title": "仅下载音频",
      "type": "boolean",
      "required": true,
      "value": true
    }]
  }]
}
```

- 每条成功结果包含 `index`、`name`、`size` 和完整的当前 `options`。封面可选，沿用首屏封面时省略。逐行更新响应不携带原始请求、Cookie、函数或任务凭证。出错的行可用 `{ "index": 1, "error": "请重新选择画质" }` 表示，其他行仍可更新。

当全局选值变化且声明了全局回调时，提交所有行的覆盖值。响应为 `{ res, previousIndexes, files: [] }`。客户端用 `res` 替换当前资源，浏览器后台保留完整请求，仅向组件发送展示字段。`previousIndexes[newIndex]` 表示旧行号，按文件 key 或路径与名称匹配。已有行迁移勾选状态和单行覆盖，新行使用 -1 并默认勾选。下一次操作使用新索引。

### 确认下载

下面是面板交给浏览器后台的确认消息，和更新接口共用选择格式。确认消息包含全部勾选行。`index` 是本次预览中从零开始的文件索引。批量选择 360P，编号为 `16`。第二集单独选择音频，后台据此省略该集的画质。

```json
{
  "batch": { "quality": 16 },
  "files": [
    { "index": 0, "overrides": {} },
    { "index": 1, "overrides": { "audioOnly": true } }
  ]
}
```

后台复核索引、目标连接、启用状态和锚点。每个已选文件都要有与最后一次编辑相符的有效结果，不能信任页面传入的任意文件名或请求。后台复制所选行的 `file.req`，按最新预览写入 `req.extension.options` 和 `opts.name`，调用 `POST /api/v1/tasks/batch`。有名称的多文件资源按资源名分组。切换服务器、停用扩展或预览失效时需要重新解析。

同一预览只允许提交一次。`data.taskIds` 的数量少于请求数时提示部分创建，发送后断线且结果未知时提示先检查 Gopeed 的任务列表，避免自动重发。任务创建成功只表示已入队，媒体轨道校验和实际下载结果由任务状态反映。

下面是[静态播放列表](#播放列表的批量画质)批量选 720p 后，第一条任务提交的内容。第二条保留手动选择的 1080p，第三条只能选 480p。

```json
{
  "req": {
    "url": "https://example.org/media/01",
    "extension": { "options": { "quality": 720 } }
  },
  "opts": { "name": "01 清晨出发.mp4" }
}
```

此例没有网页入口。调用方复制整个 `file.req` 后仅替换 `req.extension.options`，保留已有的 `req.browser`、`req.extension.identity`、`req.extension.fallback`、标签、`rawUrl` 和协议参数。另见[网页入口的任务示例](#请求继承与持久化)。

### 保存扩展偏好

`PUT /api/v1/extensions/{identity}/settings` 仍按字段名做部分更新。发送 `{"settings":{"subs":["zh","en"],"tracks":[0,2]}}`，未提到的设置保持原值。任一多选值不符合声明时，整次更新失败。再次读取扩展时，选值随 `settings[].value` 返回。

MCP 的 `update_extension_settings` 和 JS 测试工具都直接接收数组。CLI 可以传 `--setting 'subs=["zh","en"]'`。只有声明了多选的字段才按 JSON 数组读取命令行值。

## 内核与客户端实现

### 从匹配到创建

本机连接复用 [浏览器扩展 #121 的 Native Messaging v2 通道](https://github.com/GopeedLab/browser-extension/pull/121)，通过 Native Host 转发给已运行的 Gopeed。远程模式使用当前选中的 HTTP 服务。

```mermaid
sequenceDiagram
    actor U as 用户
    participant C as 浏览器内容脚本
    participant B as 浏览器扩展后台
    participant H as Gopeed
    participant E as 用户选中的下载扩展
    C->>B: 顶层页面地址
    B->>H: POST /api/v1/extensions/anchors/match 仅发送来源和路径
    H->>H: 按已启用扩展的锚点规则匹配页面
    H-->>B: 每个按钮及其所属扩展
    B-->>C: 当前页面适用的规则
    C->>C: 找到 DOM 并显示 Gopeed 按钮
    U->>C: 点击某个提供方的按钮
    C->>B: 扩展标识、锚点 ID、解析目标、页面 UA
    B->>H: POST /api/v1/extensions/anchors/match 复核当前页按钮
    H-->>B: 仍匹配的按钮及其 Cookie 声明
    B->>B: 校验消息与目标，仅为声明 cookies 的按钮读取 Cookie
    B->>H: POST /api/v1/resolve 传入 req.browser.anchor 与 req.extension，禁用回退
    H->>H: 校验所属扩展和锚点，匹配目标 URL
    H->>E: onResolve(ctx) 读取 ctx.req.url、ctx.req.browser.anchor 和 ctx.req.extension
    E-->>H: ctx.res
    break 没有可下载内容
        H-->>B: 返回业务错误，不发起普通协议请求
        B-->>C: 显示提示，结束本次解析
    end
    H->>H: 按文件补入 browser.anchor 和缺少的 extension 字段，保留文件自己的请求头
    opt 文件声明了回调
        H->>E: 首次调用 file.onOptionsChange
        E-->>H: 展示名和当前字段
    end
    H->>H: 将初始有效选值写入各文件的 req.extension.options
    H-->>B: ResolveResult，按需携带 previewId
    B-->>C: 文件名、相对路径、封面、大小、选项和默认值
    loop 用户修改选择
        C->>B: 批量值、受影响的行和各行的手动选择
        opt 需要内核计算
            B->>H: POST /api/v1/resolve/options
            H->>E: 全局修改优先调用一次资源回调，否则按文件调用
            E-->>H: 更新的展示属性
            H-->>B: 各行的名字与当前字段
        end
        B-->>C: 应用对应行的最新结果
    end
    alt 用户确认
        C->>B: 已选文件索引、批量值和单行选择
        B->>H: POST /api/v1/extensions/anchors/match 复核提供方
        B->>B: 复制已选 file.req，写入 req.extension.options 和 opts.name
        B->>H: POST /api/v1/tasks/batch
        H->>H: 保存完整的最终请求
        H-->>B: 已创建的任务 ID
        B-->>C: 创建结果
    else 用户放弃
        C->>B: 关闭预览
    end
    opt 持有 previewId
        B->>H: DELETE /api/v1/resolve/preview/{previewId}
    end
```

### 动态挂载与请求头

- **页面节点与扩展界面**。选择器匹配网站已有的元素。浏览器扩展在相应位置放入宿主节点，按钮在宿主的闭合 Shadow DOM 中，解析面板有独立的闭合 Shadow DOM。选择器中的 `>>>` 只能进入网站开放的 Shadow DOM。
- **动态挂载**只在顶层文档中生效。初次扫描没有匹配节点时仍保持监听。`MutationObserver` 合并节点和属性变更，目标出现或变为可见时挂载，移除时清理，替换时按新节点重建。浮动按钮随滚动和尺寸变化更新。列表复用节点时在点击瞬间重新取链接。单页应用切换地址时卸载旧入口和面板，再匹配新路由。
- **多个提供方**在同一节点的同一位置共用容器，每个扩展的每个锚点拥有独立按钮。重扫 DOM 不增加重复按钮。任一扩展失效、禁用或卸载后，其他有效入口继续工作。

**Cookie 按锚点声明**

- 用户点击后，浏览器后台根据最新的匹配结果，按 `identity + anchor.id` 找到按钮。只有该锚点明确写了 `"cookies": true`，后台才按发起标签页和网页地址查询 Cookie。省略或写 `false` 时不查询、不发送，UA 照常传递。
- 只为同源、路径匹配的解析目标发送 Cookie。跨站链接、无法定位存储区、非本机明文 HTTP 服务都只发送页面的 `User-Agent`。本机原生通道、回环地址及用户选定的 HTTPS 服务可接收 Cookie。
- Gopeed 根据已安装的 manifest 再次检查。向未声明或已关闭 `cookies` 的锚点传入 Cookie 会在运行脚本前被拒绝。请求头只接受 `Cookie` 和 `User-Agent`，拒绝带换行或空字符的值。解析脚本从已有的 `ctx.req.extra.header` 读取。解析阶段只有用户所选扩展的匹配脚本收到这份上下文。匹配结果、按钮、面板展示数据和 `labels` 中都不放请求头。
- B 站扩展优先使用浏览器传来的请求头，没有时沿用扩展设置和 SDK 默认值。对 `bilibili.com` 视频页，扩展会把传入的完整适用 Cookie 字符串和 UA 复制到每个文件的 `req.extra.header`。确认创建后这两项随任务保存在所选 Gopeed 服务，启动和重试时用于向 B 站重新请求播放地址。媒体请求可使用该 UA，浏览器 Cookie 不转发给媒体 CDN 或缩略图请求。用户应只向可信的下载扩展和服务发送登录信息。

### 预览中的函数与选值

`previewId` 只标识本次交互，独立于普通下载创建使用的 `rid`。[扩展事件](../pkg/download/extension.go)返回前，内核为预览保留一次 [engineSession](../pkg/download/extension_engine_session.go) 引用。42 个分 P 可以共享原来的 JS 运行时。内核按文件索引查找闭包，在同一运行时串行执行并限制执行时间，等待异步结果。释放时撤销标识、停止未完成的工作，只归还预览持有的引用。服务重启或切换服务器后需要重新解析。目录懒加载的后续方案见 [#1804](https://github.com/GopeedLab/gopeed/pull/1804)。

- 纯静态结果不需要 `previewId`，两端直接处理 `options`。混合列表可以在一次请求中发来受影响的行，内核仅为声明回调的文件调用 JS。浏览器后台保管 `previewId` 和完整请求，与发起预览的文档和端口绑定。页面面板只持有展示数据和行索引。
- 客户端按行跟踪最新一次编辑。合并连续输入，忽略迟到的旧结果。最新选择仍在计算、校验失败或预览失效时不能用旧名字提交。Flutter 的设置对话框取消编辑时丢弃草稿及其未完成响应。界面渲染、折叠或主题切换不调用回调。

### 批量和文件选择的规则

1. `res.options` 声明可批量修改的偏好，`file.options` 声明每行实际支持的字段。按 `name`、`type` 和 `multiple` 匹配。一个批量动作只影响当前结果中已勾选的文件，新勾选的行也应用当前偏好。
2. 每个字段优先使用单行手动值，其次是该行支持的批量值，最后是解析初始值。批量值与原始候选不兼容时沿用该行默认值并说明原因。多选按整组匹配。单独修改过的文件保留自己的选值。
3. 回调读取合并后的选值。展示和提交以这次返回的有效字段为准。客户端单独保留用户的编辑，不用回调输出覆盖原始字段或手动值。切换模式后仍显示的字段若选值已失效，显示原因并要求重选。缺少必填值或手动选择失效时阻止提交该行。
4. 批量面板按当前勾选行的可见字段汇总。独立全局字段无需在单文件重复声明，始终可见。按支持候选的行数显示适用数，手动覆盖与实际跟随分开统计。[播放列表示例](#播放列表的批量画质)选 720p 后，适用 2/3，实际跟随 1 条，保留 1 条单行覆盖，剩下 1 条沿用 480p。
5. 每次批量变更合成一次更新请求。优先在原运行时调用一次全局回调。未声明时按文件调用已声明的回调。

### 任务创建、启动和重试

每个扩展文件都通过独立的 `req` 沿用现有[任务创建路径](../ui/flutter/lib/features/tasks/application/pending_download.dart#L124)。从 Gopeed 客户端粘贴链接时继续走[普通解析](../pkg/download/downloader.go#L621)，从网页发起时在同一接口指定按钮所属的扩展和动作。两者共用文件选项与[批量创建协议](task-batch-api.md)。

- **解析时**，扩展为每个文件提供独立请求。Go 按[请求继承规则](#请求继承与持久化)补入锚点和缺少的扩展字段，计算首屏有效选值。文件只保留扩展在 `file.req` 里提供的请求头。没有交互界面的调用方也可以使用该文件的默认请求。
- **提交时**，后台或 Flutter 把最后一次有效预览的文件名写入 `opts.name`，手动改名优先。仅将该行当前可见且有效的值写入独立的 `req.extension.options`。静态文件直接取本地选择。任务不保存回调、预览标识、控件定义或缩略图。影响大小的选项发生变化时清除原有估算。
- **启动时**，[任务视图](../pkg/download/extension.go#L803)的 `opts` 是副本。直接给 `task.meta.opts.name` 赋值不会修改下载任务。`onStart` 可以读取已确认的选值并更新地址，无需重新计算预览。内核仍会处理非法字符和文件重名。
- **校验选值时**，浏览器、Go 和 Flutter 使用相同的类型和值规则。每个请求的 `req.extension.options` 序列化后最多 64 KiB，内核校验类型和大小。扩展用当前轨道和格式校验业务约束，错误通过现有 `onStart` 错误路径显示到任务。用户明确指定的音轨已下线时应返回可读错误。仍有效的选择按保存值执行。 [启动错误处理](../pkg/download/downloader.go#L2650)
- **持久化与恢复。** `req.browser` 和 `req.extension` 作为最终文件请求的一部分入库。`onStart`、`onError`、`onDone` 均可从 `task.meta.req` 读取。暂停后恢复、重试或重启后仍可读取同一份任务选值。旧任务缺少这些字段时，扩展继续使用既有偏好和 `labels`。
- **为兼容旧客户端**，扩展可以通过宿主能力检测决定是否提供可编辑选项，同时始终提供可消费的默认文件请求。没有选项的 Gopeed 客户端仍可拿默认 `req` 下载，已有 `rid` 创建继续按原协议传文件索引。MCP、CLI 和 REST 客户端都可以消费同一份逐文件选值，客户端的选值界面可按各自需求接入。

### 旧版浏览器扩展兼容性

**旧版浏览器扩展仍可接管普通下载。** 本机连接只有在首条消息带有 `_id` 且通过 `hello` 协商 `protocolVersion: 2` 后才切换到 v2。旧扩展直接发送不带 `_id` 的 `ping`、`create`，Host 按请求顺序逐条返回原格式的结果。远程下载继续使用 `POST /api/v1/tasks`。使用网页锚点和解析选项面板需要同时升级浏览器扩展和 Gopeed。

### 大响应传输

- **本机连接**使用 Native Messaging v2。完整响应超过 1 MiB 时，Host 按每片最多 512 KiB 原始字节拆分。Gopeed 不再限制单个 v2 响应的总字节数，也不限制同一连接上各请求合计缓存的字节数。后台校验分片、按请求重组，超时或断开时释放缓存。
- **浏览器后台到面板**也有单条消息大小限制。本机和 HTTP 两种连接都先从结果中提取预览字段，再分段传递大型预览。扩展开发者仍然返回原来的 `thumbnail` 字符串。
- **实际可用大小**取决于设备内存、运行时和超时设置。大响应可能导致界面卡顿、超时或内存不足。使用旧版 Host 或旧浏览器扩展时，原有传输限制仍可能生效。

## 验证范围

### 本次设计的验证状态

**本次代码验证。** Go 内核与两个客户端已使用 `req.browser.anchor` 和 `req.extension`。Chromium 通过本机 v2 解析 B 站第 27 P，切换画质和仅音频后提交了 `.m4a` 任务，选项仅含 `audioOnly: true`，随后释放预览。远程 HTTP 模式验证了 42 个分 P 的批量改选与单行覆盖。当前轮次的真实任务在队列暂停时创建，未下载整集。下方早期原型测试单独记录。

**旧内核兼容性。** 在 Gopeed v2.0.0 和 v2.0.0-beta.4 标签的内核中加载 B 站扩展 2.2.0。使用匿名会话解析第 27 P，序列化并恢复文件请求，运行 `onStart` 后读取音视频合并流前 4096 字节，确认 MP4 文件头。旧版保留粘贴链接和默认画质下载，新版提供网页入口及交互选项。

| 范围 | 结果 |
| --- | --- |
| 请求示例与类型 | 按本草案的目标类型在隔离环境中使用 TypeScript 严格检查。普通粘贴、定向解析、禁用回退、网页按钮和独立文件任务的示例均通过。另用 Node.js 检查了按钮请求、入口分支和 `onStart` 读取最终选值。实际内核的继承和重启恢复仍需联调。 |
| 文件选项示例 | 在隔离的 Gopeed JS 引擎中直接执行上文的 `makePart` 示例。模拟轨道依次选择 360P、HDR、仅音频、常规，返回的可见字段数依次为 3、2、1、3，恢复的画质编号为 `16`。另用 Node.js 检查批量偏好、单行覆盖和布尔开关。 |
| 内核与传输可行性 | 隔离测试中，Gopeed 的 JS 引擎在解析结束后仍能执行保留的命名闭包，本地 HTTP 测试服务能将单行和批量结果作为 JSON 返回。这只验证了执行和传输可行性。 |
| 本次集成 | Go API 与预览生命周期测试、SDK 类型及传输测试、浏览器 54 项测试和 Flutter 91 项相关测试通过。完整桌面应用和真实 HDR 仍需验收。 |

### 早期原型及独立场景验证

使用未登录的独立 Chromium 配置，在 [B 站的 42 集公开视频](https://www.bilibili.com/video/BV1BJ4m1e7g8/) 上测试浏览器扩展、B 站扩展与 Gopeed 内核。测试覆盖了远程模式下的 HTTP 接口与本机 Native Messaging v2 两条路径。锚点测试使用实际编译的 Native Host，桌面应用的 IPC 转发由隔离测试服务模拟。B 站网页截图来自实站，双扩展截图来自独立测试页。原生截图由 Flutter 组件测试渲染，输入来自普通解析接口，封面使用同一批返回地址下载的图片。完整桌面应用、冷启动和 Firefox 实站尚未联调。

| 场景 | 观察结果 |
| --- | --- |
| 页面与列表链接匹配 | B 站第 27 P 实页通过本机 v2 匹配到一个「下载视频」按钮。匹配只传视频路径，解析保留 `?p=27`。远程 HTTP 模式返回同一视频的 42 个分 P。本地测试页延迟插入 DOM 链接后挂载，点击后才通过 `req.url` 发送目标，解析请求中附带按钮 ID，无需再传列表页地址。 |
| 命中工具栏 | 显示 Gopeed 图标和「下载视频」文字，悬停提示「使用 Gopeed 下载视频」。测试页切换中英文后，两个扩展的名称分别保持 Alpha 和 Bravo。 |
| 同一锚点切换位置 | 在 B 站实页临时隐藏右侧操作组，按钮移到左侧组的右边，恢复后回到原位。两处距目标均为 6 像素，全程仅有一个按钮。测试页还验证了切换为行内插入后点击仍调用同一个锚点。 |
| 解析整套视频 | 不带 `p` 参数的页面返回 42 个分 P。浏览器和普通解析均拿到每个分 P 的 480P、360P 候选。 |
| 切换主题 | 在系统外观与扩展设置相反时检查明亮和暗黑配色。面板打开时切回跟随系统，再切换系统外观，已选的两个分 P、单集设置、展开状态和滚动位置均保留。 |
| 文件名预览与保存 | 在创建任务前，浏览器文件树随选项切换显示 `.360p.mp4`、`.m4a` 和 `.480p.mp4`。另用本地 HTTP 测试文件验证，`onStart` 能读到创建时的选值。脚本给 `opts.name` 赋新值后，任务记录和磁盘文件仍保留创建时提交的名字。 |
| 封面显示与失败处理 | B 站实页解析出 42 个分 P，首屏前五张封面均通过 HTTPS 加载成功。Chromium 测试页同时展示 HTTPS 图片与扩展从测试图片字节编码的 PNG Data URL。模拟图片服务器返回 403 时，该行恢复文件图标，三项下载均完成。Flutter 组件测试覆盖字符串传递、内嵌图片和损坏的封面。 |
| [大响应与内嵌封面](img/extension-browser-large-preview.png) | 本地测试扩展给 65 个文件各附同一张 512 × 512 的 PNG，单张 787,362 字节。解析响应共 68,254,771 字节，约 65.1 MiB。Chromium 通过本机 v2 和 HTTP 分别收到 65 个完整的图片地址，首张封面成功解码。两次都只勾选一个文件，实际下载完成，创建请求中均无封面数据。 |
| 直接编辑 | 在 42 集列表中直接改画质、切换音频，文件勾选保持不变。切换前后开关位置不变。单集面板通过空格和回车键切换，恢复之前的 360P。 |
| 旧版浏览器扩展 | 在隔离的 Chromium 中加载官方 [v1.1.5](https://github.com/GopeedLab/browser-extension/releases/tag/v1.1.5) 安装包，分别通过本机和 HTTP 接管普通下载。本机请求经过新版 Native Host 和 Flutter `HostRpcService`，由测试回调提交到 Gopeed 内核。两个 57,344 字节的文件均与测试源逐字节一致。 |
| 菜单和宽度 | 320、390 像素及桌面宽度下，检查控件没有水平溢出。长文件名配合六个选项时，点击调节图标展开音轨下拉框，选取原声和解说。按 Esc 逐层收起后创建任务，音轨值仍为 `[0, 2]`。 |
| 多选和持久化 | 示例扩展的 Flutter 设置页提交中英字幕和音轨 0、2。隔离内核重启后重新读取，JS 脚本拿到相同类型的数组。另用浏览器测试批量选择中文、首行加选英文，实际创建请求包含两组独立的字幕值。 |
| 选择与取消 | 只勾选前两集，批量选 360P，第二集改为仅音频，再切回视频并直接改选 360P。关闭面板后没有创建任务。 |
| 仅下载音频 | Chromium 在实页选择第 27 P 的音频，经本地 v2 创建任务。请求只有 `audioOnly: true` 这一个选项。任务完成，M4A 文件共 6,073,261 字节，含一条 44.1 kHz 双声道 AAC 音轨，时长约 11 分 13 秒。 |
| HDR 联动 | 使用模拟轨道验证三字段布局、批量切换、HDR 轨道选择和失效处理。Chromium 在 320 和 390 像素宽时没有横向溢出。未验证真实 HDR 视频下载。 |
| 下载一个分 P | 从完整列表只勾选第 27 P，选择 360P，后台提交 `quality: 16`。任务状态为 `done`。本地媒体检查确认 MP4 为 576 × 360，时长约 11 分 13 秒，同时包含视频轨和音轨。 |
| 多扩展和动态页面 | 测试页验证了延迟出现、替换、移除后再插入、同位置两个提供方、按提供方解析、列表链接和路由切换清理。 |
| 定向解析 | 两个扩展声明同名按钮且能解析同一目标。请求指定 A 时只运行 A 内的两个匹配脚本，指定 B 时只运行 B。单独指定 `identity` 也生效。A 停用、未命中或未返回结果时均未转交 B。普通粘贴仍依次执行 A 和 B。另在本机 v2 和远程 HTTP 分别安装三个同样命中目标的其他解析器，按钮仍由自己的扩展处理，两次均创建了两条字幕选择不同的任务。 |
| 普通协议回退 | 本机 v2 实测扩展命中后返回空结果，远程 HTTP 实测目标未命中。两次网页操作均发送 `fallback: false`，浏览器显示业务错误，测试源站未收到普通协议请求，也没有创建任务。省略 `fallback` 或传 `true` 时，接口测试验证了普通解析和资源释放。 |
| Cookie 和 UA | 同一测试页的两个扩展分别省略和开启 `cookies`，只有开启的按钮收到测试 Cookie，两者均收到 UA。内核测试覆盖未声明、显式关闭和客户端自行添加标志。更新扩展后，撤销 Cookie 声明或删除按钮会使旧的带 Cookie 请求被拒绝。B 站扩展测试覆盖解析与启动时的请求头、扩展设置回退和媒体 CDN 隔离。 |
| Flutter 文件树 | 320、390、700 和 1024 像素宽度下验证批量、逐行改画质、重新勾选和创建。桌面端另测画质、HDR 和开关直接切换，窄屏另测设置面板。在 1200 像素宽的窗口中直接改字幕、从「+2」改序号，再取消单项字幕勾选。多选与长期设置共用下拉组件。 |
| 两端下载结果 | 将 Flutter 生成的单个第 27 P 批量请求提交到同一隔离内核。与网页入口同选 360P，两个 MP4 的 SHA-256 一致。 |
| Gopeed JS 和 Skill | 将原型阶段的静态选项示例经 TypeScript 编译后安装到隔离内核。同一网址的两个按钮分别返回 1 和 2 个文件，普通解析返回 1 个。无效 ID 被拒绝。媒体地址替换为本地测试地址后，两项任务分别使用 360P 和 480P 完成。 |
| 兼容与异常 | 覆盖未启动时被动读取、切换目标、禁用扩展、重复文件索引、错误的选值类型和轨道不再可用。Firefox 已验证构建，实站截图与下载结果来自 Chromium。 |

### 实施与验收

**需要跨组件验证的两件事**

1. **回调属于产生它的脚本。** 多个匹配脚本可以先后修改同一个结果。内核需保留每个回调所属的 JS 运行时。后一个脚本替换文件时，内核应释放已失效的回调引用。按最终文件顺序分配索引，预览期间不因排序或过滤改变索引。
2. **分别验证字段补充和任务恢复。** 用带锚点、默认画质、Cookie 和 UA 的同一请求解析两个文件。第一行只返回 URL，第二行指定不同的画质和自己的请求头。核对两行都带有锚点、扩展标识和显式的 `fallback: false`，第一行采用原画质且没有网页请求头，第二行保留自己的画质和请求头。切换仅音频后确认隐藏的画质不会重新出现。重启服务后，检查各任务独立的选值和请求头。`onStart`、`onError`、`onDone` 仍按原有 URL 和标签规则匹配。若文件请求包含 Cookie，还需检查后续事件中哪些扩展可以读取它。

| 组件 | 验收重点 |
| --- | --- |
| Gopeed 内核 | 用锚点规则匹配页面，定向解析时只检查指定扩展的脚本。验证排除、禁用、多提供方和无结果时的行为。同一脚本创建的文件回调共享该脚本的运行时，覆盖首次计算、部分行失败、异步超时、越权使用其他预览的索引、重复释放、扩展停用与服务重启。释放预览后任务仍可恢复和重试。 |
| JS SDK 与开发 Skill | 区分 `getExtensions()` 和 `matchBrowserAnchors()` 的返回类型。扩展侧允许文件携带回调。REST 类型和 JSON 均不含函数。验证仅静态选项、布尔开关、回调更新候选和无选项的既有扩展。 |
| 浏览器扩展 | 验证动态挂载、锚点授权、同页多个入口和页面切换。快速改变选值，旧结果不能覆盖新选择。确认时逐项核对文件名与选值。补齐实际桌面 IPC 和 Firefox 联调。 |
| Flutter | 检查批量适用数、单行覆盖、取消草稿、手动改名、隐藏后恢复、失败重试与窄屏体验。同一组操作应产生与浏览器一致的任务请求。 |
| 下载扩展 | B 站先验证单集、分 P、画质、HDR 和仅音频，检查不再可用的轨道。后续用播放列表、音轨、字幕和附件验证通用性。 |

多个链接共用全局控件时，每个链接仍保留自己的预览会话，扩展可以在回调中增删文件。
