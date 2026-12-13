# 扩展文件树按需加载

## 背景与需求

网盘和代码仓库可能有多层目录。用户只想下载 `src/main.ts` 时，如果扩展先递归读取整个仓库，打开面板也要等所有无关目录读取完毕。

1. 打开时只读取根目录，展开哪个目录就读取它的直接子项。
2. 勾选整个目录时由 Gopeed 自动遍历该分支。用户可以取消，读取失败后可以从失败处重试。
3. 下载时保留相对路径和各个文件的选项。已支持完整列表的扩展可以继续原有写法。

这份草案依赖 [#1723](https://github.com/GopeedLab/gopeed/pull/1723)。[原型截图](#原型截图) · [扩展开发 API](#扩展开发-api) · [互斥类型](#互斥类型) · [内核与客户端实现](#内核与客户端实现)

## 原型截图

以下截图来自本地模拟仓库 `gopeed-demo`。浏览器原型通过 HTTP 连接本地 Gopeed，Flutter 组件使用同一示例的解析数据。原型使用目录标识重新调用解析器，验证范围是文件树交互、遍历和路径保留。`loadFiles` 与文件选项回调共享预览的正式链路仍待联调。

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

### 扩展怎么写

已有扩展继续用 `ctx.res.files` 一次返回完整文件列表，`files[].path` 和按索引创建任务的行为保持不变。需要按层加载的扩展可以改用 `ctx.res.loadFiles`。根目录和子目录共用一种写法。

```js
gopeed.events.onResolve(async (ctx) => {
  const root = await api.getRoot(ctx.req.url)

  ctx.res = {
    name: root.name,
    loadFiles: () => listFiles(root.id)
  }
})

async function listFiles(parentId) {
  const items = await api.list(parentId)
  return items.map(({ name, isDirectory, id, downloadUrl }) => {
    if (isDirectory) {
      return { name, loadFiles: () => listFiles(id) }
    }
    return { name, req: { url: downloadUrl } }
  })
}
```

`api.getRoot` 和 `api.list` 由站点扩展实现。这里的 `id` 是站点自己的目录标识，保存在闭包里。扩展可以用路径或其他上下文替代它。创建子目录时只登记函数，展开时才调用。

| 扩展返回值 | Gopeed 的处理 |
| --- | --- |
| 根资源有 `files` | 沿用完整列表模式。 |
| 根资源有 `loadFiles` | 首次解析时调用一次，随解析响应返回第一层。 |
| 子项有 `name` 和 `loadFiles` | 显示可展开的目录。 |
| 子项有 `name` 和独立的 `req` | 可声明 `options` 和 `onOptionsChange`，相对路径由父目录逐层生成。 |

每次 `loadFiles()` 返回一个 Promise，结果是当前层的文件和目录数组。只有子目录的一层也有效，空数组表示空目录，抛出异常表示本次获取失败。目录名和文件名各占一个路径段。

### 文件选项

`loadFiles` 只负责列出一层。文件节点沿用 [#1723 的文件回调](extension-download-options.md#文件选项回调)。例如目录返回的报告可以选择是否嵌入图片。用户切换开关后，文件名随之更新，目录无需重新加载。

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

type ResolveResource =
  | (Omit<Resource, 'files'> & { files: ResolveFile[], loadFiles?: never })
  | (LazyDirectory & Pick<Resource, 'options'>)

type LazyDirectory = {
  name: string
  files?: never
  loadFiles: () => Promise<(LazyDirectory | FileEntry)[]>
  req?: never
  onOptionsChange?: never
}

type FileEntry = Omit<ResolveFile, 'path' | 'size'> & {
  size?: number
  req: Request
  files?: never
  loadFiles?: never
}
```

完整列表分支保留 `Resource` 的必填字段。懒加载分支需要目录名和回调，根目录也可以声明批量选项。子目录递归使用同一类型，文件由独立的 `req` 标识。

```ts
declare const resource: Resource
declare const loadFiles: LazyDirectory['loadFiles']

const eager: ResolveResource = resource
const lazy: ResolveResource = { name: 'src', loadFiles }

// @ts-expect-error 展开已有资源会同时带上 files 和 loadFiles
const both: ResolveResource = { ...resource, loadFiles }

// @ts-expect-error files 和 loadFiles 都未提供
const neither: ResolveResource = { name: 'src', size: 0, range: false }
```

`?: never` 也能拦住通过变量或对象展开传入的冲突值。开启 `exactOptionalPropertyTypes` 后，显式传入 `undefined` 也会报错。扩展应直接省略未使用的字段。

为覆盖纯 JS 扩展，内核应在读取原始解析结果时校验字段是否存在及其类型。两个字段同时出现、都缺失或值的类型不对时，返回明确错误。即使 `files` 是空数组，也不能同时提供 `loadFiles`。

## 内核与客户端实现

### 文件树交互

| 操作 | 浏览器和 Flutter 的预期行为 |
| --- | --- |
| 打开懒加载资源 | 只展示第一层，默认不勾选。计数显示「已选 / 已加载」，总数和总大小未知时不推算。 |
| 展开、收起、再展开 | 首次展开读取一层，同一目录并发请求合并，成功结果在本次预览内复用。 |
| 勾选目录 | 只递归加载该目录下尚未读取的分支。显示进度，完成后选中所有后代文件。期间可以取消。 |
| 子目录读取失败 | 标出失败的目录，保留已有选择和成功结果。重试从失败处继续。未完成的整目录选择不能静默提交为部分下载。 |
| 取消勾选 | 停止继续遍历该分支，清除其后代的勾选，迟到的响应不能重新勾选。 |
| 确认下载 | 只提交选中的文件，保留相对路径。即使只选一个文件，也保留它所在的目录层级。 |

沿用 [#1723 的批量规则](extension-download-options.md#批量和文件选择的规则)。对新加载的行先计算默认预览，勾选后应用当前批量设置。单行手动值优先。确认时只把当前生效的字段写入各文件的 `req.extensionOptions`，预览名或用户手改的名字写入 `opts.name`。通过[批量创建接口](task-batch-api.md)提交并保留相对路径。已创建任务可以独立启动和重试。

按层加载能减少浏览时的请求。勾选整个根目录仍需遍历全树，单个目录内的超长列表也仍需一次返回。本草案暂不定义目录内分页。

### Go 如何调用 JS 回调

目录和文件共用 [#1723 的预览更新协议](extension-download-options.md#预览更新协议)和同一个 `previewId`。下载扩展的函数都留在 Gopeed。以下以展开 `src` 为例。

1. `onResolve` 返回 `loadFiles` 时，内核保留这次解析的运行时并调用根目录函数一次。首屏返回第一层文件以及可展开的目录标识。本次预览即使尚未发现动态文件选项，也要能继续展开子目录。
2. 内核为每个子目录登记闭包。扩展返回 `{ name: 'src', loadFiles: () => listFiles(id) }`，客户端拿到的目录描述可表示为 `{ "name": "src", "loadFiles": "dir_1" }`。字符串仅作传输示意。
3. 用户展开 `src` 时，浏览器后台或 Flutter 携带 `previewId` 和目录标识请求下一层。内核核对归属，在原运行时执行目录闭包。每个新文件获得预览内稳定的文件索引。即使两个目录都返回「第一行」，两者的索引也不同。缓存命中时复用原索引。
4. 对带 `onOptionsChange` 的文件，内核登记文件回调并计算首屏字段。后续用 `POST /api/v1/resolve/options` 携带 `previewId`、批量值和文件索引对应的手动选择。行重排、折叠或目录返回顺序变化不改变映射。选项联动不触发目录加载。
5. 浏览器后台保管会话标识、目录标识和原始文件请求，内容脚本只接收展示信息与对应的行索引。确认后，任务没有任何闭包或预览标识依赖。

### 会话与兼容性

- 内核复用 [engineSession](../pkg/download/extension_engine_session.go)。目录读取和行回调在原 JS 运行时调度，单次调用有取消与超时处理。一个分支加载失败可以重试，不提前释放其他分支。
- 面板关闭或任务创建完成后，客户端调用 `DELETE /api/v1/resolve/preview/{previewId}`。内核同时撤销目录标识与文件索引，释放预览引用。扩展停用或会话过期时也应清理。服务重启后需要重新解析。
- 完整列表仍走 #1723 的协议。旧客户端遇到不支持的按层加载时，需提示升级或由扩展回退到完整列表，避免把根目录的文件误当作完整结果。

## 评审与后续验证

- **扩展接口**。重点评审函数式 `loadFiles` 的使用体验和运行时保留成本。如果需要在服务重启后继续浏览，可再评估用可序列化的目录参数配合独立事件。
- **内核**。验证原事件结束后闭包仍能访问上下文，两个预览不能互用目录标识，取消、超时和重复关闭不会泄漏运行时或影响其他资源。
- **客户端与 SDK**。沿用 #1723 的预览标识与释放请求，另行确定目录读取请求和能力协商方式。用同一扩展覆盖浏览器本机通道、远程 HTTP 和 Flutter，验证新增文件的批量设置、单行联动、同名文件隔离以及任务重试。
