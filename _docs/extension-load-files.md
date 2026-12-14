# 扩展文件树按需加载

## 背景与需求

网盘分享里可能有几十层目录，单个相册也可能有 1 万张照片。用户只想下载其中一张时，打开面板和展开相册都应尽快看到可选的文件。

1. 扩展可以一次返回完整列表，也可以按目录加载。两种方式都能指定初始展开层级。按目录加载时，每个目录可独立决定是否分页。
2. 勾选整个目录时由 Gopeed 自动读完该目录及其子目录的所有页。用户可以取消，读取失败后可以从失败页重试。
3. 下载时保留相对路径和各个文件的选项。已支持完整列表的扩展可以继续原有写法。

这份草案依赖 [#1723](https://github.com/GopeedLab/gopeed/pull/1723)。[原型截图](#原型截图) · [加载方式](#加载方式) · [网盘分享示例](#网盘分享示例) · [根名称与任务组](#根名称与任务组) · [初始加载层级](#初始加载层级) · [互斥类型](#互斥类型) · [内核与客户端实现](#内核与客户端实现)

## 原型截图

以下截图来自本地模拟仓库 `gopeed-demo`。浏览器原型通过 HTTP 连接本地 Gopeed，Flutter 组件使用同一示例的解析数据。原型使用目录标识重新调用解析器，验证范围是文件树交互、遍历和路径保留。目录内分页、初始加载层级以及 `loadFiles` 与文件选项回调共享预览的正式链路仍待联调。

| 打开面板，已加载 2 个文件 | 展开 src，已加载 3 个文件 |
| --- | --- |
| ![根目录列出三个折叠目录和两个文件](img/extension-load-files-root.png) | ![展开 src 后显示 components、utils 和 main.ts](img/extension-load-files-expand.png) |

| 勾选 src，读取 components 失败 | 重试成功，选中 src 下的 6 个文件 |
| --- | --- |
| ![失败行给出目录路径和重试按钮](img/extension-load-files-retry.png) | ![选中六个文件后可以确认下载](img/extension-load-files-selected.png) |

这次浏览器测试依次请求了 `root → src → components（失败）→ components（重试）→ utils → icons`。`docs` 和 `tests` 始终没有被访问。确认前任务数为零，确认后 6 个测试文件下载完成，保留了 `gopeed-demo/src/components/icons/Folder.svg` 等相对路径。

[查看 Flutter 窄屏截图](img/extension-load-files-mobile.png)

![Flutter 桌面文件树显示已选 6 个文件，已加载 8 个文件](img/extension-load-files-desktop.png)

## 扩展开发 API

### 加载方式

**按层加载和分页都可选。** 在根资源上，`files` 和 `loadFiles` 二选一。使用 `loadFiles` 时，目录项上的回调负责展开下一层，返回值中的 `nextCursor` 负责读取当前目录的下一页。

两种方式都可以省略根资源的 `name`，按普通任务下载。子目录和文件各自需要非空的 `name`。

| 使用场景 | 扩展怎么写 |
| --- | --- |
| 一次返回整份分享 | 用 `ctx.res.files` 返回所有文件，子目录写在 `files[].path` 中，沿用按索引创建任务的方式。 |
| 只按层加载 | 用 `loadFiles()` 返回 `{ items }`，一次列完当前目录的直接子项。每个子目录提供自己的 `loadFiles`。 |
| 只分页 | 例如分享里只有 1 万张照片。根目录的 `loadFiles(cursor)` 每次返回一页文件，有下一页时附上 `nextCursor`。 |
| 按层加载并分页 | 根目录和子目录各自决定是否分页。小目录一次列完，大目录滚动续载。 |

### 网盘分享示例

假设用户打开一份名为「旅行资料」的网盘分享。根目录、攻略和地图都能一页列完，照片目录有 1 万张照片，每页 100 张。

```text
旅行资料/
├── 行程.pdf
├── 照片/
│   ├── IMG_00001.jpg
│   ├── …
│   └── IMG_10000.jpg
└── 攻略/
    ├── 交通.pdf
    └── 地图/
        └── 地铁.png
```

示例中的 `drive.getShare` 读取分享名称和根目录 ID，`drive.list` 列出指定目录的一页。两者由网盘扩展实现。目录 ID 保存在回调里，页大小由扩展根据网盘接口决定。

```js
gopeed.events.onResolve(async (ctx) => {
  const root = await drive.getShare(ctx.req.url)

  ctx.res = {
    name: root.name ?? '', // 可省略，本例用分享名作为任务组名。
    initialLevel: 2,
    loadFiles: (cursor) => listFiles(root.id, cursor)
  }
})

async function listFiles(parentId, cursor) {
  const page = await drive.list(parentId, { cursor, limit: 100 })
  const items = page.items.map(({ name, isDirectory, id, downloadUrl }) => {
    if (isDirectory) {
      return { name, loadFiles: (cursor) => listFiles(id, cursor) }
    }
    return { name, req: { url: downloadUrl } }
  })
  return page.nextCursor == null ? { items } : { items, nextCursor: page.nextCursor }
}
```

设为 `initialLevel: 2` 后，面板先展示根目录，再自动展开「照片」和「攻略」，列出前 100 张照片、`交通.pdf` 和折叠的「地图」目录。向下滚动接近第 100 张照片时，Gopeed 用照片目录的游标读取第 101 至 200 张。展开「地图」时才请求地图目录，选中 `地铁.png` 后保存到 `旅行资料/攻略/地图/地铁.png`。

### 根名称与任务组

扩展可以省略 `ctx.res.name`，也可以传 `''`。内核将缺省、空串或全空白的根名称统一为 `''`，客户端收到的 `Resource.name` 仍是字符串。根名称为空时，文件树直接展示根下的子项，保存时保留各级子目录。

以上面的多文件分享为例，即使只勾选 `地铁.png`，也按[现有的扩展资源分组规则](../ui/flutter/lib/features/tasks/application/pending_download.dart#L30)创建任务。下表的路径相对于用户选择的下载目录。

| 根资源 | 批量创建方式 | 保存路径 |
| --- | --- | --- |
| `{ loadFiles }` 或 `{ name: '', loadFiles }` | `group: false`，各文件独立创建任务 | `攻略/地图/地铁.png` |
| `{ name: '旅行资料', loadFiles }` | `group: true`，`groupName: '旅行资料'` | `旅行资料/攻略/地图/地铁.png` |

有名称的多文件资源按根名称建组。整个资源只有一个文件时，创建普通任务，根名称仅用于保留目录层级。

懒加载时，若确认下载时仍有未读页或子目录，可能只发现了一个文件。对这种总数未知且有根名称的资源，本草案建议按多文件资源建组，避免为统计数量而遍历整棵树。

### 初始加载层级

根资源可选填 `initialLevel`，取正整数。无论是否提供根名称，根目录本身是第 0 层，根目录的直接子项是第 1 层。使用 `loadFiles` 时，默认值为 `1`。下表只统计列目录的请求。

| `initialLevel` | 自动展开的目录 | 示例中的初始请求 |
| --- | --- | --- |
| 省略或 `1` | 旅行资料 | 1 次，读取根目录 |
| `2` | 旅行资料、照片、攻略 | 3 次，额外读取照片和攻略的第一页 |
| `3` | 旅行资料、照片、攻略、地图 | 4 次，再读取地图的第一页 |

初始展开只沿各目录的第一页逐层进行。请求数取决于这一页有多少个目录。例如根目录第一页有 100 个子目录时，设为 `2` 会多发 100 次列目录请求。滚动续页或手动展开后新发现的子目录默认折叠。用户仍可继续展开任意层级，勾选整目录时会遍历全部层级和分页。

使用 `files` 时，扩展已经提供所有文件。`initialLevel` 只控制初始展开层级，省略时沿用客户端原有的展开方式。

### 目录内分页

Gopeed 首次调用 `loadFiles()` 时省略游标。回调返回当前目录这一页的 `items` 和可选的 `nextCursor`。有下一页时，Gopeed 将 `nextCursor` 原样传给同一个目录回调。扩展可以返回站点的游标，也可以把页码编码成字符串。省略 `nextCursor` 表示已经到末页，即使某一页的 `items` 为空，也按游标判断能否继续。抛出异常表示本页读取失败。同一目录的分页链如果再次返回已使用的游标，内核应将该页视为读取失败，以免循环加载。目录名和文件名各占一个路径段。

上游支持分页时，扩展每次只请求、转换和返回一页。只支持全量返回的上游可以用同一个回调返回单页 `{ items }`，这时仍需一次从上游读取整个目录。

### 文件选项

`loadFiles` 每次只列出一个目录的一页。文件节点沿用 [#1723 的文件回调](extension-download-options.md#文件选项回调)。例如目录返回的报告可以选择是否嵌入图片。用户切换开关后，文件名随之更新，目录无需重新加载。

```js
function report(name, req) {
  return {
    name,
    req: { ...req, extensionOptions: { images: true } },
    options: [{ name: 'images', title: '嵌入图片', type: 'boolean', value: true }],
    onOptionsChange({ name, values }) {
      return values.images ? {} : { name: name.replace(/\.pdf$/, '.text.pdf') }
    }
  }
}
```

若允许批量修改，根资源在 `res.options` 中声明匹配的 `images` 字段。`onStart` 读取 `task.meta.req.extensionOptions.images`，按选值获取文件。目录节点只负责加载，文件节点只负责本行联动。

### 互斥类型

**设置 `ctx.res` 时，`files` 和 `loadFiles` 必须二选一。** 扩展不处理当前请求时，仍可省略整个 `ctx.res`。以下使用 #1723 提议的扩展侧 `ResolveFile`，它在 `FileInfo` 上增加可选的 `onOptionsChange`。两种文件列表共用这一文件类型。REST 响应只含可序列化数据。

```ts
import type { Request, Resource } from '@gopeed/types'
import type { ResolveFile } from 'gopeed'

type ResolveResource = {
  name?: string
  initialLevel?: number
} & (
  | (Omit<Resource, 'name' | 'files'> & { files: ResolveFile[], loadFiles?: never })
  | (Omit<LazyDirectory, 'name'> & Pick<Resource, 'options'>)
)

type LazyDirectory = {
  name: string
  files?: never
  loadFiles: (cursor?: string) => Promise<FilePage>
  req?: never
  onOptionsChange?: never
}

type FilePage = {
  items: ((LazyDirectory | FileEntry) & { initialLevel?: never })[]
  nextCursor?: string
}

type FileEntry = Omit<ResolveFile, 'path' | 'size'> & {
  size?: number
  req: Request
  files?: never
  loadFiles?: never
}
```

扩展侧的 `ResolveResource` 允许两种分支都省略根名称。完整列表沿用 `Resource` 的其他必填字段。懒加载根资源只需提供 `loadFiles`，还可以声明批量选项。子目录由 `name` 和 `loadFiles` 标识，文件由 `name` 和独立的 `req` 标识。整棵树共用根资源的 `initialLevel`。

```ts
declare const resource: Resource
declare const loadFiles: LazyDirectory['loadFiles']

const eager: ResolveResource = resource
const lazy: ResolveResource = { loadFiles }
const share: ResolveResource = { name: '旅行资料', initialLevel: 2, loadFiles }

// @ts-expect-error 子目录必须提供 name
const unnamedFolder: FilePage = { items: [{ loadFiles }] }

// @ts-expect-error 只有根资源可以指定初始层级
const nested: FilePage = { items: [{ name: '地图', initialLevel: 2, loadFiles }] }

// @ts-expect-error 展开已有资源会同时带上 files 和 loadFiles
const both: ResolveResource = { ...resource, loadFiles }

// @ts-expect-error files 和 loadFiles 都未提供
const neither: ResolveResource = { name: 'src', size: 0, range: false }
```

`?: never` 也能拦住通过变量或对象展开传入的冲突值。开启 `exactOptionalPropertyTypes` 后，显式传入 `undefined` 也会报错。扩展应直接省略未使用的字段。

为覆盖纯 JS 扩展，内核应在读取原始解析结果时校验 `files` 和 `loadFiles` 是否存在及其类型。两个字段同时出现、都缺失或值的类型不对时，返回明确错误。即使 `files` 是空数组，也不能同时提供 `loadFiles`。根名称若提供须为字符串，子目录和文件的名称必须是非空的单个路径段。遇到 `initialLevel` 时，内核校验它位于根资源上，且值为大于等于 1 的整数。

## 内核与客户端实现

### 文件树交互

| 操作 | 浏览器和 Flutter 的预期行为 |
| --- | --- |
| 打开懒加载资源 | 先展示根目录的第一页，再按 `initialLevel` 逐层自动展开。默认不勾选。计数显示「已选 / 已加载」，总数和总大小未知时不推算。 |
| 展开、收起、再展开 | 首次展开读取第一页，再展开时复用本次预览已加载的各页和续页位置。 |
| 滚动到目录末尾附近 | 有下一页的展开目录（含根目录）在已加载的直接子项后显示「加载更多」行。用户滚动接近该行时自动请求该目录的下一页，也可手动触发。新页追加到该目录，保留滚动位置和已有勾选。收起的目录停止触发滚动加载。 |
| 勾选目录 | 自动读取该目录及其后代尚未读取的所有页，复用浏览时已加载的页。显示进度，完成后选中所有后代文件。期间可以取消。 |
| 读取某页失败 | 在对应目录显示重试入口，保留成功页和已有选择。用原游标重试失败页，失败时暂停该页的自动加载。整目录选择完成前不能提交。 |
| 取消勾选 | 停止继续遍历该分支，清除其后代的勾选，迟到的响应不能重新勾选。 |
| 确认下载 | 只提交选中的文件，保留相对路径。即使只选一个文件，也保留它所在的目录层级。 |

沿用 [#1723 的批量规则](extension-download-options.md#批量和文件选择的规则)。对新加载的行先计算默认预览，勾选后应用当前批量设置。单行手动值优先。确认时只把当前生效的字段写入各文件的 `req.extensionOptions`，预览名或用户手改的名字写入 `opts.name`。通过[批量创建接口](task-batch-api.md)提交并保留相对路径。已创建任务可以独立启动和重试。

客户端限制自动展开的并发数，优先处理用户手动展开的目录。用户收起某个分支时，停止该分支待执行的自动展开，迟到的响应只写入缓存。自动展开、手动展开和整目录遍历共用同一页的请求与结果。取消遍历后，滚动加载仍可使用已经成功的页。

目录还有下一页时，客户端应保留展开入口和续页位置，即使当前页为空。追加和折叠时沿用已加载行的标识。即使用户逐个勾选了所有已加载文件，只要还有未读的页或子目录，该目录仍显示部分选中。

### Go 如何调用 JS 回调

目录和文件共用 [#1723 的预览更新协议](extension-download-options.md#预览更新协议)和同一个 `previewId`。下载扩展的函数都留在 Gopeed。以下以展开网盘分享中的「照片」为例。

1. `onResolve` 返回 `loadFiles` 时，内核保留这次解析的运行时并调用根目录函数一次。首次响应返回根目录标识、第一页内容和可选的续页标识。两种加载方式都在 `res` 中透传扩展声明的 `initialLevel`。客户端收到首屏后按层级发起后续目录请求。
2. 内核为每个子目录登记闭包。扩展返回 `{ name: '照片', loadFiles: (cursor) => listFiles(id, cursor) }`，客户端拿到的目录描述可表示为 `{ "name": "照片", "loadFiles": "dir_1" }`。字符串仅作传输示意。
3. 浏览器后台或 Flutter 携带 `previewId` 和目录标识请求该目录的一页，请求续页时另带上一次响应中的续页标识。内核核对标识归属，在原运行时执行目录闭包，并把扩展返回的游标登记为该目录的下一个续页标识。内核按预览、目录和页缓存成功结果，合并同页并发请求。每个新文件获得预览内稳定的索引，重复请求同一页时复用原索引。
4. 对带 `onOptionsChange` 的文件，内核登记文件回调并计算首屏字段。后续用 `POST /api/v1/resolve/options` 携带 `previewId`、批量值和文件索引对应的手动选择。行重排、折叠或目录返回顺序变化不改变映射。选项联动不触发目录加载。
5. 浏览器后台保管会话标识、目录及续页标识和原始文件请求，内容脚本只接收展示信息与对应的行索引。确认后，任务没有任何闭包或预览标识依赖。

### 会话与兼容性

- 内核复用 [engineSession](../pkg/download/extension_engine_session.go)。目录读取和行回调在原 JS 运行时调度，单次调用有取消与超时处理。一个分支加载失败可以重试，不提前释放其他分支。
- 面板关闭或任务创建完成后，客户端调用 `DELETE /api/v1/resolve/preview/{previewId}`。内核同时撤销目录标识、续页标识与文件索引，释放预览引用。扩展停用或会话过期时也应清理。服务重启后需要重新解析。
- 完整列表仍走 #1723 的协议。旧客户端遇到不支持的按层加载时，需提示升级或由扩展回退到完整列表，避免把根目录第一页误当作完整结果。

## 评审与后续验证

- **扩展接口**。重点评审函数式 `loadFiles` 的使用体验和运行时保留成本。如果需要在服务重启后继续浏览，可再评估用可序列化的目录参数配合独立事件。
- **内核**。验证原事件结束后闭包仍能访问上下文，两个预览不能互用目录标识，续页标识也不能在不同目录之间混用。验证同页并发、失败重试、取消、超时和重复关闭不会重复登记文件、泄漏运行时或影响其他资源。
- **客户端与 SDK**。沿用 #1723 的预览标识与释放请求，另行确定目录分页请求和能力协商方式。用网盘分享示例覆盖浏览器本机通道、远程 HTTP 和 Flutter，核对各初始层级的请求数，验证收起分支能停止自动展开、滚动时按目录追加且不重复，以及中间页失败后可重试并完成整目录勾选。同时覆盖新增文件的批量设置、单行联动、同名文件隔离以及任务重试。
