# 扩展文件树按需加载

**设计草案，依赖 [#1723](https://github.com/GopeedLab/gopeed/pull/1723)。** 先合入[浏览器锚点与下载选项](extension-download-options.md)，再引入目录懒加载。浏览器扩展和 Flutter 继续共用文件选项、批量设置和任务创建规则。

用户打开一个代码仓库，只想下载 `src/main.ts`。打开面板时列出根目录，展开 `src` 时再列出它的直接子项。到这里用户就可以下载这个文件，整个过程只访问两个目录。勾选整个 `src` 时，Gopeed 才继续遍历它下面的子目录。

## 扩展怎么写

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
| 子项有 `name` 和独立的 `req` | 复用文件节点和 `FileInfo.options`，相对路径由父目录逐层生成。 |

每次 `loadFiles()` 返回一个 Promise，结果是当前层的文件和目录数组。只有子目录的一层也有效，空数组表示空目录，抛出异常表示本次获取失败。目录名和文件名各占一个路径段。

## 互斥类型

**设置 `ctx.res` 时，`files` 和 `loadFiles` 必须二选一。** 扩展不处理当前请求时，仍可省略整个 `ctx.res`。

建议将扩展 SDK 的 `OnResolveContext.res` 声明为 `res?: ResolveResource`。沿用 #1723 的 `Resource`，其中 `files: FileInfo[]` 必填。回调只出现在扩展侧的类型中，REST 响应仍然只包含可序列化的数据。

```ts
import type { FileInfo, Request, Resource } from '@gopeed/types'

type ResolveResource =
  | (Resource & { loadFiles?: never })
  | (LazyDirectory & Pick<Resource, 'options'>)

type LazyDirectory = {
  name: string
  files?: never
  loadFiles: () => Promise<(LazyDirectory | FileEntry)[]>
  req?: never
}

type FileEntry = Omit<FileInfo, 'path' | 'size'> & {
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

## 文件树交互

| 操作 | 浏览器和 Flutter 的预期行为 |
| --- | --- |
| 打开懒加载资源 | 只展示第一层，默认不勾选。计数显示「已选 / 已加载」，总数和总大小未知时不推算。 |
| 展开、收起、再展开 | 首次展开读取一层，同一目录并发请求合并，成功结果在本次预览内复用。 |
| 勾选目录 | 只递归加载该目录下尚未读取的分支。显示进度，完成后选中所有后代文件。期间可以取消。 |
| 子目录读取失败 | 标出失败的目录，保留已有选择和成功结果。重试从失败处继续。未完成的整目录选择不能静默提交为部分下载。 |
| 取消勾选 | 停止继续遍历该分支，清除其后代的勾选，迟到的响应不能重新勾选。 |
| 确认下载 | 只提交选中的文件，保留相对路径。即使只选一个文件，也保留它所在的目录层级。 |

沿用 [#1723 的批量规则](extension-download-options.md#批量和文件选择的规则)。根资源通过 `res.options` 提供批量设置。新加载的文件在勾选后参与批量设置，显式单行选择优先。用户确认时，把最终值写入各文件的 `req.extensionOptions`，通过[批量创建接口](task-batch-api.md)提交。已创建任务可以独立启动和重试。

按层加载能减少浏览时的请求。勾选整个根目录仍需遍历全树，单个目录内的超长列表也仍需一次返回。本草案暂不定义目录内分页。

## Go 如何调用 JS 回调

`loadFiles` 是 Gopeed 下载扩展里的函数。Go 内核保留函数引用，客户端与内核之间只传可序列化的数据。以下以展开 `src` 为例。

1. 普通解析或浏览器锚点解析运行 `onResolve`。内核在原 JS 运行时调用根目录的 `loadFiles()`，保存返回的子目录回调。
2. 内核给每个目录分配仅在本次预览有效的标识。扩展返回的 `{ name: 'src', loadFiles: () => listFiles(id) }`，传给客户端时可以表示为 `{ "name": "src", "loadFiles": "dir_1" }`。这里的字符串仅示意传输格式。
3. 用户展开 `src`。Flutter 或浏览器后台携带本次预览和目录的标识请求下一层。浏览器内容脚本只拿到展示数据和行索引，后台保管标识与完整文件请求。
4. 内核核对预览归属和扩展状态，在原 JS 运行时调用对应函数，等待 Promise 完成，再返回同样结构的下一层。目录标识不写入下载任务。

### 会话与兼容性

- [扩展事件执行](../pkg/download/extension.go)结束时会尝试关闭空闲运行时。拟复用 [engineSession 的 Retain 和 Release](../pkg/download/extension_engine_session.go)，在事件返回前保留懒加载预览所需的运行时。后续回调使用独立的取消和超时控制。
- 面板关闭、任务创建完成、扩展停用或预览过期后，撤销目录标识并释放预览持有的引用。连接意外断开时由过期机制兜底。服务重启或预览失效后提示重新解析。
- 完整列表模式继续使用原有协议。需要对旧客户端明确提示升级或提供完整列表回退，避免只看见根目录文件就误认为已获取全部内容。

## 原型截图

以下截图来自本地模拟仓库 `gopeed-demo`。浏览器原型通过 HTTP 连接本地 Gopeed，Flutter 组件使用同一示例的解析数据。原型使用目录标识重新调用解析器，验证范围是文件树交互、遍历和路径保留。**本文提出的 JS 闭包跨请求调用仍待验证。**

| 打开面板，已加载 2 个文件 | 展开 src，已加载 3 个文件 |
| --- | --- |
| ![根目录列出三个折叠目录和两个文件](img/extension-load-files-root.png) | ![展开 src 后显示 components、utils 和 main.ts](img/extension-load-files-expand.png) |

| 勾选 src，读取 components 失败 | 重试成功，选中 src 下的 6 个文件 |
| --- | --- |
| ![失败行给出目录路径和重试按钮](img/extension-load-files-retry.png) | ![选中六个文件后可以确认下载](img/extension-load-files-selected.png) |

这次浏览器测试依次请求了 `root → src → components（失败）→ components（重试）→ utils → icons`。`docs` 和 `tests` 始终没有被访问。确认前任务数为零，确认后 6 个测试文件下载完成，保留了 `gopeed-demo/src/components/icons/Folder.svg` 等相对路径。

[查看 Flutter 窄屏截图](img/extension-load-files-mobile.png)

![Flutter 桌面文件树显示已选 6 个文件，已加载 8 个文件](img/extension-load-files-desktop.png)

## 评审与后续验证

- **扩展接口**。重点评审函数式 `loadFiles` 的使用体验和运行时保留成本。如果需要在服务重启后继续浏览，可再评估用可序列化的目录参数配合独立事件。
- **内核**。验证原事件结束后闭包仍能访问上下文，两个预览不能互用目录标识，取消、超时和重复关闭不会泄漏运行时或影响其他资源。
- **客户端与 SDK**。确定预览标识、加载和释放请求的格式以及能力协商方式。用同一扩展覆盖浏览器本机通道、远程 HTTP 和 Flutter，验证新增文件的批量设置、单行覆盖以及任务重试。
