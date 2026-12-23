# 扩展文件树按需加载

## 背景与需求

假设网盘相册有 1 万张照片，用户打开面板、勾选相册，随后又取消勾选。整个过程中只需加载用户浏览过的内容。**勾选记录下载范围，点击「下载」才遍历选中的目录并补齐剩余分页。**

扩展在根资源上实现一次 `loadFiles`。Gopeed 内核保留函数，给客户端返回可序列化的第一页。浏览器后台或 Flutter 根据返回值给文件树接入加载回调。

| 场景 | Gopeed 的行为 |
| --- | --- |
| 打开面板 | `res.files` 是完整列表，`res.lazyFiles` 是懒加载根目录的第一页。两者只返回一个。 |
| 展开目录、滚动浏览 | 按需读取该目录的一页。每个目录各自记录续页位置。 |
| 勾选、反选、取消勾选 | 只更新选择规则。未展开的目录也能整项选中。 |
| 点击「下载」 | 内核复用已读页，遍历选中范围。解析和选项校验通过后再批量创建任务。 |

本草案基于已合入主线的 [#1723](https://github.com/GopeedLab/gopeed/pull/1723)。[扩展开发 API](#扩展开发-api) · [文件树如何识别懒加载](#文件树如何识别懒加载) · [点击下载时解析选择](#点击下载时解析选择) · [原型截图](#原型截图)

## 扩展开发 API

### 加载方式

在 `onResolve` 中设置 `ctx.res` 时，`files` 和 `loadFiles` 二选一。根名称和 `initialLevel` 都可省略。扩展每次只返回指定目录的直接子项，Gopeed 负责调度。

| 场景 | 扩展怎么写 |
| --- | --- |
| 全量加载 | `files` 一次给出所有文件，子目录写在 `files[].path` 中。 |
| 只按层加载 | `loadFiles({ folderId })` 返回 `{ items }`，目录项提供 `name` 和 `folderId`。 |
| 只分页 | `loadFiles({ cursor })` 每次返回一页文件，有下一页时附上 `nextCursor`。 |
| 按层加载并分页 | `loadFiles({ folderId, cursor })` 同时支持两种能力。各目录独立决定是否分页。 |

### 网盘分享示例

```text
旅行资料/
├── 行程.pdf
├── 照片/          1 万张，每页 100 张
└── 攻略/
    ├── 交通.pdf
    └── 地图/
        └── 地铁.png
```

下面三个例子使用同一个网盘适配器 `drive`。每个例子独立设置 `ctx.res`。根目录首次调用收到空对象 `{}`，子目录收到扩展之前返回的 `folderId`。文件带独立的 `req`，相对路径由 Gopeed 沿目录树生成。

#### 只按层加载

当网盘能一次列完当前目录时，可以省略游标。以下代码写在 `onResolve` 中，`root` 是分享根目录。

```js
function toEntry(item) {
  if (item.isDirectory) {
    return { name: item.name, folderId: item.id }
  }
  return { name: item.name, req: { url: item.downloadUrl } }
}

ctx.res = {
  async loadFiles({ folderId = root.id }) {
    const entries = await drive.listAll(folderId)
    return { items: entries.map(toEntry) }
  }
}
```

例如第一层返回 `{ name: '攻略', folderId: '1002' }`。用户展开「攻略」时，内核再次调用根资源的 `loadFiles({ folderId: '1002' })`。返回的子目录也只需提供名称和标识。

#### 只分页

如果分享链接直接指向相册，可用同一个 `toEntry` 转换照片。示例中 `drive.list` 一次只取一页，页大小由扩展决定。

```js
async function listPage(folderId, cursor) {
  const page = await drive.list(folderId, { cursor, limit: 100 })
  const items = page.items.map(toEntry)
  return page.nextCursor == null ? { items } : { items, nextCursor: page.nextCursor }
}

ctx.res = {
  loadFiles: ({ cursor }) => listPage(root.id, cursor)
}
```

#### 按层加载并分页

复用上面两个辅助函数。目录 ID 和游标都由内核传回，扩展只注册这一个回调。

```js
gopeed.events.onResolve(async (ctx) => {
  const root = await drive.getShare(ctx.req.url)
  ctx.res = {
    name: root.name ?? '',
    initialLevel: 2,
    loadFiles: ({ folderId = root.id, cursor }) => listPage(folderId, cursor)
  }
})
```

### 根名称与任务组

扩展可以省略 `ctx.res.name`，也可以传 `''`。内核将缺省、空串或全空白的根名称统一为 `''`。根名称为空时，文件树直接展示根下的子项，保存时保留各级子目录。

以上面的多文件分享为例，即使只勾选 `地铁.png`，也按[现有的扩展资源分组规则](../ui/flutter/lib/features/tasks/application/pending_download.dart#L155)创建任务。下表的路径相对于用户选择的下载目录。

| 根资源 | 批量创建方式 | 保存路径 |
| --- | --- | --- |
| `{ loadFiles }` 或 `{ name: '', loadFiles }` | `group: false`，各文件独立创建任务 | `攻略/地图/地铁.png` |
| `{ name: '旅行资料', loadFiles }` | `group: true`，`groupName: '旅行资料'` | `旅行资料/攻略/地图/地铁.png` |

有名称的多文件资源按根名称建组。整个资源只有一个文件时，创建普通任务，根名称仅用于保留目录层级。选中范围解析完成后，若其他分支尚未读取，整个资源的文件总数仍未知，草案建议对有根名称的资源建组，省去为计数而读取未选目录的开销。

### 初始加载层级

根资源可选填正整数 `initialLevel`。无论根名称是否存在，根目录是第 0 层，直接子项是第 1 层。下表只统计示例中的列目录请求。

| `initialLevel` | 自动展开的目录 | 初始请求 |
| --- | --- | --- |
| 省略或 `1` | 旅行资料 | 1 次，读取根目录 |
| `2` | 旅行资料、照片、攻略 | 3 次，额外读取照片和攻略的第一页 |
| `3` | 旅行资料、照片、攻略、地图 | 4 次，再读取地图的第一页 |

初始展开只沿各目录的第一页逐层进行。若根目录第一页有 100 个子目录，设为 `2` 会多发 100 次请求。客户端应限制并发，优先处理手动展开。滚动续页或手动展开后新发现的子目录默认折叠。使用 `files` 时，`initialLevel` 只控制初始展开层级，省略时沿用客户端原有的展开方式。

### 目录内分页

每个目录的第一页都省略 `cursor`，每次续页都传回同一目录上次返回的 `nextCursor`。扩展可以使用站点游标或编码成字符串的页码。省略 `nextCursor` 表示末页。`items` 为空但有续页时仍保留「加载更多」。抛出异常表示本页失败。上游只支持全量返回时，单页 `{ items }` 仍需读取整个当前目录。

### 文件选项

目录项只负责标识目录。文件项沿用 [#1723 的文件回调](extension-download-options.md#文件选项回调)。例如用户切换「嵌入图片」后，只更新报告这一行的文件名。

```js
function report(name, req) {
  return {
    name,
    req,
    options: [{ name: 'images', title: '嵌入图片', type: 'boolean', value: true }],
    onOptionsChange({ file, options }) {
      return options.images ? {} : { name: file.name.replace(/\.pdf$/, '.text.pdf') }
    }
  }
}
```

若允许批量修改，扩展在根资源的 `options` 中声明匹配字段。`onStart` 从 `task.meta.req.extension.options.images` 读取最终选择。

### 全局选项改变文件列表时

[#1723 的全局回调](extension-download-options.md#预览更新协议)可以返回完整的新列表，用 `previousIndexes` 迁移原有选择。例如打开「下载弹幕」可以为视频增加 XML 文件。完整列表继续支持这种用法。

懒加载时，用户可能只看过 100 项，其余 9,900 项还没有索引。用当前页替换整棵树会丢失未读目录、游标和排除规则。

**JS 同时声明两个回调时，`loadFiles` 优先。** 内核识别到有效的 `loadFiles` 后，跳过资源级 `res.onOptionsChange` 的注册和调用，继续解析。即使后续加载失败，也按原有读页错误流程处理。

- `res.options` 仍可批量设置匹配的文件选项，后续加载的文件也继承当前选择。`file.onOptionsChange` 正常执行。
- 只依赖资源级回调的独立开关不会触发业务逻辑。例如「下载弹幕」不会额外生成 XML 文件。需要这项能力时可使用全量模式。
- TypeScript 保留 `onOptionsChange?: never`，在编译时提示开发者该回调在懒加载下不会生效。

### 互斥类型

以下是扩展 SDK 的输入类型。完整列表保留 `Resource` 的其他必填字段，懒加载根资源只需提供 `loadFiles`。扩展不处理这个请求时可以省略整个 `ctx.res`。

```ts
import type { Request, Resource } from '@gopeed/types'
import type { ResolveFile, ResolveResource as FullResource, ResourceOptionsChangeContext } from 'gopeed'

type ResolveResource = {
  lazyFiles?: never
  name?: string
  initialLevel?: number
} & (
  | (Omit<FullResource, 'name'> & { loadFiles?: never })
  | (Pick<Resource, 'options'> & { loadFiles: LoadFiles, files?: never, onOptionsChange?: never })
)

type LoadFiles = (ctx: LoadFilesContext) => Promise<FilePage>

interface LoadFilesContext {
  folderId?: string
  cursor?: string
}

interface FilePage {
  items: (FolderEntry | FileEntry)[]
  nextCursor?: string
}

interface Entry {
  name: string
  path?: never
  initialLevel?: never
  files?: never
  loadFiles?: never
}

interface FolderEntry extends Entry {
  folderId: string
  options?: never
  req?: never
  onOptionsChange?: never
}

type FileEntry = Entry & Omit<ResolveFile, 'path' | 'size' | 'req'> & {
  size?: number
  req: Request
  folderId?: never
}
```

```ts
declare const resource: Resource
declare const loadFiles: LoadFiles

const eager: ResolveResource = resource
const withGlobal: ResolveResource = {
  ...resource,
  onOptionsChange: ({ res }: ResourceOptionsChangeContext) => ({ files: res.files })
}
const lazy: ResolveResource = { loadFiles }

// @ts-expect-error SDK 提示资源级回调在懒加载下会被忽略
const replaceTree: ResolveResource = { loadFiles, onOptionsChange: () => ({ files: [] }) }
const share: ResolveResource = { name: '旅行资料', initialLevel: 2, loadFiles }
const folder: FolderEntry = { name: '照片', folderId: '1001' }

// @ts-expect-error 子目录只返回数据
const nested: FolderEntry = { ...folder, loadFiles }

// @ts-expect-error 文件和目录互斥
const mixed: FilePage = { items: [{ ...folder, req: { url: 'https://example.org/a' } }] }

// @ts-expect-error 同时提供了 files 和 loadFiles
const both: ResolveResource = { ...resource, loadFiles }

// @ts-expect-error 缺少 files 或 loadFiles
const neither: ResolveResource = { name: 'src', size: 0, range: false }
```

`lazyFiles` 是内核生成的响应字段。JS 运行时仅对上述回调组合采用优先级规则。`files` 和 `loadFiles` 仍须二选一，其他类型校验保持不变。子项名称必须是非空的单个路径段，目录的 `folderId` 是非空字符串，文件必须提供有效的独立请求。只有根资源可声明 `initialLevel`。

## 客户端 API

### 文件树如何识别懒加载

**客户端看 `res.lazyFiles`，文件树组件看有没有传入 `onLoadFiles`。** `loadFiles` 是留在扩展运行时的 JS 函数。内核调用一次 `loadFiles({})`，把根目录第一页放进 `res.lazyFiles`。客户端直接展示这一页。

| 扩展设置 | `POST /api/v1/resolve` 返回 | 客户端如何接入文件树 |
| --- | --- | --- |
| `ctx.res.files` | `data.res.files` 完整文件数组 | 按文件的 `path` 建树，展开和收起都在本地完成。 |
| `ctx.res.loadFiles` | `data.previewId` 和 `data.res.lazyFiles` 根目录第一页 | 挂载这一页，给文件树传入 `onLoadFiles`。 |

`previewId` 也用于完整列表的动态文件选项。`initialLevel` 在两种模式下都能设置。`folderId` 标识目录，`nextCursor` 只说明**当前目录**还有下一页。即使根目录没有续页，下面的「照片」仍可按需展开。

以「旅行资料」为例，改用默认层级 `1`。以下响应示例只展示 `{ code, msg, data }` 中的 `data`。

```json
{
  "id": "",
  "previewId": "p1",
  "res": {
    "name": "旅行资料",
    "lazyFiles": {
      "items": [
        { "index": 0, "name": "行程.pdf", "path": "", "size": 0, "req": { "url": "https://example.org/trip.pdf" } },
        { "name": "照片", "folderId": "d1" },
        { "name": "攻略", "folderId": "d2" }
      ]
    }
  }
}
```

懒加载文件都有独立请求，沿用 [#1723 的解析结果](extension-download-options.md#解析请求与结果)中 `id: ""` 的语义。内核补齐相对路径、大小（未知时填 `0`）和预览内稳定的文件索引。客户端接收的类型如下。

```ts
import type { FileInfo } from '@gopeed/types'

type PreviewFolder = { name: string, folderId: string, index?: never }
type PreviewFile = FileInfo & { index: number, req: Request, folderId?: never }
type PreviewPage = { items: (PreviewFolder | PreviewFile)[], nextCursor?: string }

type ResolveResult = {
  suggestedDownloadDir?: string
  extensionIdentity?: string
  extensionTitle?: string
} & (
  | {
      id: string
      previewId?: string
      res: Resource & { initialLevel?: number, lazyFiles?: never }
    }
  | {
      id: ''
      previewId: string
      res: Pick<Resource, 'name' | 'options'> & {
        initialLevel?: number
        lazyFiles: PreviewPage
        files?: never
      }
    }
)
```

扩展返回的 `folderId` 和游标可以是网盘内部值。内核给客户端的是本次预览中的引用，例如 `d1` 对应网盘目录 `1001`，`c1` 对应该目录的游标 `100`。客户端原样传回。响应中同时出现 `files` 和 `lazyFiles`、两者都缺失或懒加载缺少 `previewId` 时，客户端应报告协议错误。

### 展开目录和翻页

新增 `POST /api/v1/resolve/files`，请求体为 `{ previewId, folderId?, cursor? }`，返回一页 `PreviewPage`。省略 `folderId` 指根目录，省略 `cursor` 指第一页。首次解析已经给出了根目录第一页。

| 操作 | 客户端请求体 | 内核调用同一个扩展函数 |
| --- | --- | --- |
| 展开「照片」 | `{"previewId":"p1","folderId":"d1"}` | `loadFiles({ folderId: '1001' })` |
| 滚到第 100 张附近 | `{"previewId":"p1","folderId":"d1","cursor":"c1"}` | `loadFiles({ folderId: '1001', cursor: '100' })` |
| 根目录本身有续页时 | `{"previewId":"p1","cursor":"r1"}` | `loadFiles({ cursor: rootCursor })` |

例如「照片」第一页包含 100 项和 `nextCursor: "c1"`，第一项为 `{ index: 1, name: 'IMG_00001.jpg', path: '照片', size: 0, req: { url: '…' } }`。翻页只追加到「照片」下。展开「攻略」使用自己的目录标识和续页位置。

### 文件树组件

下面用 JS 示意客户端控制器如何把解析结果接给文件树。每个来源创建一次数据源，后续通过行更新通知组件。`onLoadFiles?: (folderKey: string) => Promise<void>` 是客户端本地回调。浏览器面板通过消息通知后台加载，Flutter 由控制器直接调用内核 API。

```js
function treeProps({ previewId, res }) {
  if (res.lazyFiles === undefined) {
    return { rows: buildTree(res.files), initialLevel: res.initialLevel }
  }

  const source = createLazySource(previewId, res.lazyFiles)
  return {
    rows: source.rows,
    initialLevel: res.initialLevel ?? 1,
    onLoadFiles: (folderKey) => source.loadFiles(folderKey)
  }
}
```

控制器将带 `folderId` 的项映射成目录行。每个目录（含根）都有本地 `folderKey`。**「照片」刚出现时还没有子节点，但它的状态是 `unloaded`，所以仍显示展开箭头。** 调用回调时，控制器根据 `folderKey` 找到目录引用和游标，请求一页后更新子项与加载状态。

| 目录行状态 | 文件树行为 |
| --- | --- |
| `unloaded` | 展开时调用 `onLoadFiles(folderKey)` 读取第一页。 |
| `loading` | 显示进度，同一页只请求一次。 |
| `loaded` 且 `hasMore` | 有 `nextCursor`。在直接子项末尾显示「加载更多」，滚动接近或手动点击时调用同一回调。 |
| `loaded` 且无 `hasMore` | 收起再展开只用缓存。子项为空时隐藏展开箭头。 |
| `error` | 保留之前的子项和游标，用户点击重试时再调同一回调。 |

收起目录后停止触发该目录的滚动加载。上述回调只用于浏览，勾选和取消勾选都不调用它。

- 文件行用来源标识和稳定的 `index` 作键。排序、追加、折叠不改变键。浏览器后台保管 `previewId`、目录及续页引用和完整请求，按来源页面和端口隔离。页面面板只拿展示数据和本地行标识。
- Flutter 需要先区分加载方式。懒加载首屏可能只有目录，应跳过 [`PendingDownload` 的默认全选和空文件列表回退](../ui/flutter/lib/features/tasks/application/pending_download.dart#L179-L235)。`hasSelection` 也要识别已选的目录或根，用户无需先展开才能下载。

## 内核与客户端实现

### 与主线解析流程的衔接

以下调整属于懒加载实现，主线已有的全量解析和任务创建流程保持兼容。

| 环节 | 接入要求 |
| --- | --- |
| [解析入口](../pkg/download/downloader.go#L678) | 先识别并校验 `loadFiles`，再判断是否需要协议回退。只有目录或首个空页也可以是有效结果。区分回调失败、客户端不支持和扩展未处理，避免误下载分享页。 |
| [文件预览](../pkg/download/preview.go#L113) | 即使第一页没有文件回调，也要为加载函数保留会话。每个成功页一次性登记新增文件和回调，静态行也占用索引。浏览和遍历都刷新 15 分钟空闲计时。 |
| [请求继承](../pkg/download/extension.go#L411) | 首屏、滚动和下载时发现的文件统一调用 `WithResolveDefaults`，保留锚点、扩展标识、回退策略和文件优先的选值。沿用原有请求校验和名称、封面处理，避免把网页请求头复制到文件请求。 |
| 浏览器和 Flutter | 解码时先区分完整列表与懒加载，再校验各自的必填字段。按来源和稳定索引保存原始请求与手动选值，允许索引不连续。懒加载仅凭 `previewId` 无法判断是否有动态选项，选项变动时可统一向现有预览接口提交受影响的行，内核只对有回调的行执行 JS。 |
| 任务提交 | 分组依据整个资源，避免用当前页或勾选数量推断。根名称为空也要保留 `file.path`。带全局字段的多个来源按 `extensionIdentity` 和 `extensionTitle` 展示，每个来源独立保存会话。 |

### 文件树交互

| 操作 | 选择和读取行为 |
| --- | --- |
| 打开面板 | 懒加载默认不勾选。先展示根目录第一页，再按 `initialLevel` 逐层展开。收起分支后停止该分支待执行的自动展开。 |
| 勾选「照片」 | 记录「包含照片及所有后代」。即使目录从未展开，也立即显示勾选并允许点击「下载」。不请求目录或后续页。 |
| 展开「照片」，取消第 2 张 | 展开时取第一页，新出现的文件继承父目录选择。取消勾选只增加一条排除规则，父目录显示部分选中。 |
| 取消勾选整个「照片」 | 清除该目录下的旧选择和例外。若上级已全选，则记录排除此目录。迟到的页面按最新规则显示。 |
| 逐个选完可见文件 | 只选中这些文件。只要仍有未读页或未展开的未知分支，父目录保持部分选中。 |
| 勾选根目录或「全选」 | 范围包含根下所有文件、其余分页和子目录。下载前可以再排除个别文件或整个子目录。 |

选择规则按最具体的一项生效，文件覆盖所在目录，子目录覆盖祖先，根默认未选。再次整体勾选或取消某个目录时，用新选择替换该子树的旧规则。统计时可显示「已选 1 个目录，排除 1 个文件」，避免把已加载数量当成最终文件总数。

### 点击下载时解析选择

完整列表沿用现有提交流程。懒加载时，如果只选了具体文件，直接使用这些文件的独立请求。**懒加载选择范围包含整目录或全选时**，客户端在点击「下载」后固定当前选择和选项，调用新增的 `POST /api/v1/resolve/selection`。浏览器和 Flutter 共用内核的遍历实现。文件树无需展开所有节点，扩展仍然一次只列一页。

例如「照片」的前两页已经看过，第 2 张照片的预览索引为 `2`。用户想下载其余所有照片。首次请求如下。

```json
{
  "previewId": "p1",
  "selection": {
    "folders": [{ "folderId": "d1", "selected": true }],
    "files": [{ "index": 2, "selected": false }]
  }
}
```

`selection.root` 是可选布尔值，省略为 `false`。`folders` 和 `files` 只传相对于上级的例外，均可省略。下载全部内容只需 `{ "previewId": "p1", "selection": { "root": true } }`。内核跳过排除的分支，只处理其中被单独重新选中的子项。

1. 内核从选中范围开始读取，复用已经缓存的页，依次沿各目录的 `nextCursor` 继续，并遍历选中的子目录。上例复用前 2 页，只需再读 98 页，得到 9,999 张照片。「攻略」和「行程.pdf」均不参与。
2. 每次响应返回 `{ files: PreviewFile[], nextCursor?: string }`。内核限制单次处理的页数和文件数。客户端有续页时继续向同一接口发送 `{ "previewId": "p1", "cursor": "s1" }`，其中 `s1` 是上次返回的遍历游标，绑定本次预览和选择快照。它与浏览单个目录的游标分别校验。没有续页才算遍历完成。
3. 客户端显示「正在解析，已找到 N 个文件」，按 `index` 去重，无需把所有文件插入可见树。取消时中止当前请求，停止拉取并忽略迟到的结果。读取失败时展示失败位置，使用原请求重试，复用已成功的页。选择变化后重新提交选择规则。取消、解析失败或结果为空时均不创建任务。
4. 按 [#1723 的批量规则](extension-download-options.md#批量和文件选择的规则)处理新增文件。手动选值优先，其次是适用的批量值，最后是文件默认值。动态选项沿用 `POST /api/v1/resolve/options`，按预览和文件索引计算。选项校验失败时定位到具体文件，允许修改后继续。
5. 解析和校验全部完成后，复制各文件的 `req`，保存生效的 `req.extension.options`、最终的 `opts.name` 和相对目录，再通过 [`POST /api/v1/tasks/batch`](task-batch-api.md) 提交。现有接口无法向已有任务组追加成员，同一组一次提交。批量创建可能部分成功，客户端不能自动重发整批。已创建任务可以独立启动和重试。

这里的分批返回限制了单次解析的工作量。沿用现有批量创建协议时，客户端仍要在提交前收齐选中的文件请求。整组选中 1 万个文件时需要验证内存占用和请求体大小。

### Go 如何调用 JS 回调

- 内核复用 [engineSession](../pkg/download/extension_engine_session.go)，为一个 `previewId` 保留根资源的一个 `loadFiles` 函数。目录引用定位参数，文件索引定位可选的 `onOptionsChange`。两类回调在同一运行时调度，支持超时和取消。文件选项变更不会触发目录读取。
- 自动展开、手动浏览和下载遍历共享按预览、目录和页记录的缓存。同页并发合并，成功页重试返回相同文件索引。遍历续页请求也可用同一游标重试，重复请求返回同一批结果。失败页保留重试入口，停止自动续页。内核校验目录、索引和游标归属，检测目录祖先循环和重复续页游标，防止无限遍历。

### 会话与兼容性

- 客户端通过 `POST /api/v1/resolve?supportsLazyFiles=true` 声明能解析新结果。请求体沿用 #1723 的 `{ id?, req }`。这个开关只声明能力，加载方式仍由扩展选择。未声明支持的客户端可以照常接收完整列表，遇到仅支持懒加载的资源时返回明确的升级提示，避免把第一页当成全部文件。
- 面板关闭或任务创建完成后，客户端调用 `DELETE /api/v1/resolve/preview/{previewId}`。内核释放根加载函数、文件回调、页缓存、选择快照和各类标识。预览过期、扩展停用时也清理。服务重启或切换服务器后需要重新解析。

## 评审与后续验证

草案中的类型示例通过了 TypeScript 严格模式检查。用 Node.js 运行文中的扩展和组件示例，模拟内核调度，确认初始层级 `1`、`2`、`3` 分别读取 1、3、4 次。浏览两页照片后整目录下载并排除第 2 张，模拟中只多读取 98 页，得到 9,999 个不同的文件。以下项目仍需在实际实现中验证。

- 用 JS 同时声明两种回调，让资源级回调一旦执行就抛错。验证首屏和翻页成功，修改批量选项后已有行与新加载行的文件回调生效，资源级回调调用次数为零。再用全量列表验证资源级回调仍能执行。
- 在浏览器本机通道、远程 HTTP 与 Flutter 验证两种解析结果。覆盖带 `previewId` 的完整列表、第一页只有目录、只有文件且无续页、空页仍有续页等场景。
- 核对三个初始层级的请求数。验证勾选和取消不会多读一页，浏览后下载能复用成功页，根目录全选、排除子树、单独重新选择和失败重试都不漏选、不重复。
- 验证原事件结束后的闭包可用性、跨预览隔离、失效与重复关闭。用 1 万个文件实测选项预览、请求传输、批量创建成本和取消时的资源释放。

## 原型截图

以下截图来自早期原型，只展示文件树布局、目录读取、失败重试和路径保留。原型在勾选时立即遍历，本稿将遍历推迟到点击「下载」后。浏览器通过 HTTP 连接本地 Gopeed，按目录标识重新调用解析器。Flutter 组件使用同一模拟仓库 `gopeed-demo` 的数据。

| 打开面板，已加载 2 个文件 | 展开 src，已加载 3 个文件 |
| --- | --- |
| ![根目录列出三个折叠目录和两个文件](img/extension-load-files-root.png) | ![展开 src 后显示 components、utils 和 main.ts](img/extension-load-files-expand.png) |

| 旧原型读取 components 失败 | 重试成功，选中 src 下的 6 个文件 |
| --- | --- |
| ![失败行给出目录路径和重试按钮](img/extension-load-files-retry.png) | ![选中六个文件后可以确认下载](img/extension-load-files-selected.png) |

这次浏览器测试依次请求了 `root → src → components（失败）→ components（重试）→ utils → icons`。`docs` 和 `tests` 始终没有被访问。确认前任务数为零，确认后 6 个测试文件下载完成，保留了 `gopeed-demo/src/components/icons/Folder.svg` 等相对路径。

[查看 Flutter 窄屏截图](img/extension-load-files-mobile.png)

![Flutter 桌面文件树显示已选 6 个文件，已加载 8 个文件](img/extension-load-files-desktop.png)
