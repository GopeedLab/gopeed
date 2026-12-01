# 扩展解析结果的文件选项与批量设置

状态为设计草案。示例使用 YouTube 播放列表，协议适用于返回独立文件请求的其他扩展。

## 背景

YouTube 扩展 #23 在解析时读取全局画质、音轨、字幕和输出偏好，为每条视频生成一个主文件和所需的附件。它把偏好写入各文件请求的 labels，在下载启动时挑选实际媒体流。这个流程让用户配置一次就能自动下载。要为某一条视频临时换画质或音轨，目前需要先调整扩展设置再解析。Gopeed #1720 为这条链路提供媒体处理能力，可以作为本方案的背景。 [YouTube 需求 #22](https://github.com/monkeyWie/gopeed-extension-youtube/issues/22) · [YouTube 扩展 #23](https://github.com/monkeyWie/gopeed-extension-youtube/pull/23) · [Gopeed #1720](https://github.com/GopeedLab/gopeed/pull/1720)

Gopeed 的解析结果已经携带文件列表。扩展文件由各自的 `req` 创建，BT 等协议可以通过解析结果 ID 和文件索引创建。草案在前一条路径上增加封面预览、文件选项和批量设置，沿用现有创建请求及任务持久化。 [解析路径](../pkg/download/downloader.go#L650) · [逐文件建任务](../ui/flutter/lib/features/tasks/application/pending_download.dart#L92) · [批量 API](task-batch-api.md)

## 界面原型

桌面端在文件树上方为当前解析结果提供批量设置。在下面的例子中，批量选择了 720p。第一条跟随批量值，第二条保留用户手动设定的 1080p，第三条只有 480p。

![桌面解析面板显示批量画质、三条视频的封面和不同画质来源](img/extension-download-options-desktop.png)

窄窗口里，选项在展开的文件行内纵向排列。独立字幕和封面文件继续用复选框勾选。

![窄窗口中的单文件选项、封面和独立字幕与封面文件](img/extension-download-options-mobile.png)

## 解析协议

| 位置 | 类型 | 用途 |
| --- | --- | --- |
| `res.options` | `Setting[]`，可选 | 声明该解析结果有哪些批量设置。 |
| `res.files[].options` | `Setting[]`，可选 | 声明该文件有哪些设置以及真实可用值。文件须提供独立的 `req`。 |
| `res.files[].thumbnail` | `{ url: string }`，可选 | 文件行的缩略图地址。 |
| `res.files[].req.extensionOptions` | `Record<string, string \| number \| boolean \| (string \| number)[]>`，可选 | 解析时携带默认选值，确认时携带最终选值。每个数组的元素类型一致。 |

复用扩展 manifest 里的 `Setting` 和 `Option` 定义。Go 侧可以把共享类型移入 `pkg/base`，并让现有扩展类型通过别名引用。Flutter 可以复用 Setting 的序列化和控件，在表单状态里保存有类型的值。扩展的长期配置页面和文件行可共享控件，各自管理作用域和保存时机。 [现有 Setting 定义](../pkg/download/extension.go#L650) · [Flutter 设置组件](../ui/flutter/lib/features/extensions/presentation/widgets/extension_setting_field.dart#L8)

| Setting 字段 | 文件与批量设置的语义 |
| --- | --- |
| `name` | 在同一层唯一。批量和文件字段同名且 `type`、`multiple` 一致时参与匹配。扩展应让同名字段及候选值具有相同含义。 |
| `title`、`description` | 控件标题和可选说明。Gopeed 以纯文本渲染。 |
| `type` | 沿用 `string`、`number`、`boolean`。字符串或数字带 `options` 时显示下拉框，其余沿用文本框、数字框和布尔开关。 |
| `value` | 文件字段的初始值来自解析。批量字段省略 `value` 时显示「使用各文件默认值」。批量字段提供 `value` 时，打开面板即按批量规则应用。 |
| `required` | 仅对启用的字段检查。未填值缺省或为 `null`。空字符串和空数组视为空，`false` 和 `0` 是有效值。 |
| `options` | 候选项沿用 `{ label, value }`。值在字段内唯一，比较时保留 JSON 类型。 |
| `multiple` | 可选。为 `true` 时要求存在 `options`，`type` 为 `string` 或 `number`，`value` 与提交值都使用同类型、无重复的数组。 |
| `enabledWhen` | 可选，可设在文件字段或候选项上。结构为 `{ 字段名: [允许值] }`，只引用该文件中排在前面的单值字段。同一键满足一个值即可，多个键须同时满足。 |

扩展声明应保证字段名、候选值、默认值和依赖引用有效。宿主校验格式并报告无效声明，防止面板渲染或创建时误用非法值。对于未知的可选字段，可忽略该字段附加信息。对于无法解释的字段类型，客户端应显示不支持，并仅在已有有效默认值时允许直接创建。首版的 `enabledWhen` 适用于文件字段和文件候选项。批量候选的适用性由每行计算。

### 示例一 · 播放列表的批量画质

扩展用数字表示画质，用户看到的标签保留 `p`。以下是扩展侧构造返回值的示意，`requests` 是扩展已经解析出的独立请求。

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
      { url: `data:image/webp;base64,${coverBase64}` }),
    file('02 林间小径.mp4', requests[1], [1080, 720], 1080),
    file('03 山顶日落.mp4', requests[2], [480], 480),
  ],
}
```

### 示例二 · 内嵌字幕与附件

单视频行可以提供 `audioTrack` 和 `embeddedSubtitle` 两个单选字段。`audioTrack` 的候选值使用稳定的轨道标识，标签显示语言和原声或配音。`embeddedSubtitle` 可以包含关闭、简体中文和英文，并用 `enabledWhen: { embedSubtitles: [true] }` 关联排在前面的 `boolean` 开关。假如用户要同时保存简体中文 SRT 和原始封面，扩展在 `files` 中分别提供 `视频.zh-Hans.srt` 和 `视频.cover.jpg`，用户可以单独勾选。

### 示例三 · 批量音轨偏好

批量设置可以声明 `audioPreference`，例如 `original` 或 `en-first`。逐文件的同名字段使用相同值语义，扩展为每条视频挑实际音轨。如果用户显式选择了一个具体的 `audioTrack`，扩展优先使用该轨道。`audioTrack` 的 ID 只需要在同一视频的候选集中稳定。一个视频的轨道 ID 可以继续用在它自己的选择、校验和重试中。

## 批量和文件选择的规则

1. 批量设置绑定一个 `ResolveResult`，当前只影响该结果中已勾选的文件。给其他链接的解析结果单独显示批量栏。勾选变化后重新计算适用数量，刚勾选的文件按当前批量设置计算有效值。
2. 同一个字段按「显式的单行选值 → 适用的批量值 → 解析初始值」求值。按字段顺序求值，使下游条件能读取上游最终值。只有候选和值约束都满足的批量值才适用。多选批量值按整组匹配，避免悄悄少下用户选的字幕。
3. 批量下拉框展示每个候选的适用数，分母为当前已勾选且声明了匹配字段的文件数。另显示实际跟随批量的数量和保留单行覆盖的数量。上例选 720p 后，适用 2/3，实际跟随 1 条，保留 1 条单行覆盖，剩下 1 条使用自己的 480p。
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
    E-->>C: files、批量设置、逐文件选项和默认 req
    C->>C: 计算每个勾选文件的最终选值
    C->>H: createTask 或 createTaskBatch，逐文件传 req
    H->>H: 校验选值结构并持久化 req
    H->>E: onStart，读取 task.meta.req.extensionOptions
    E->>E: 验证实际可用轨道并按选值构建媒体流
    E-->>H: 更新任务的下载 URL
```

- **解析。** 扩展把打开面板时各行生效的默认值写入每个 `file.req.extensionOptions`，API 调用方可以直接提交返回的 `req`。若批量字段也声明了初始值，扩展按同一套批量和条件规则计算各行的请求默认值。
- **提交。** Gopeed 客户端复制已勾选行的 `req`，将该行已启用字段的最终值写进独立的 `extensionOptions`。批量上下文、控件定义和缩略图仍留在解析结果。文件选择走现有 `createTaskBatch.reqs[].req`，普通 API 调用也可把同一个 `req` 传给 `createTask`。修改会影响文件体积的选项时清除旧大小估算，后续由实际下载元数据确定。
- **校验与执行。** Go 和 Dart 使用相同的类型和值规则。Go 校验请求的 JSON 类型与大小。扩展用当前轨道和格式校验业务约束，错误通过现有 `onStart` 错误路径显示到任务。用户明确指定的音轨已下线时应返回可读错误。仍有效的选择按保存值执行。 [启动错误处理](../pkg/download/downloader.go#L2650)
- **持久化。** 选值随 `Request` 入库。暂停后恢复、重试或应用重启都通过 `task.meta.req.extensionOptions` 读同一份快照。普通任务或旧任务省略该字段时，扩展继续读取原来的偏好和 labels。扩展可以在 `onStart` 中据此重建 Blob URL。
- **兼容性。** 扩展可以通过宿主能力检测决定是否提供可编辑选项，同时始终提供可消费的默认文件请求。没有选项的 Gopeed 客户端仍可拿默认 `req` 下载，已有 `rid` 创建继续按原协议传文件索引。MCP、CLI 和 REST 客户端都可以消费同一份逐文件选值，客户端的选值界面可按各自需求接入。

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

示例省略该扩展原请求里的身份标签等字段。调用方复制整个 `file.req` 后仅替换 `extensionOptions`，以保留扩展匹配和请求参数。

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

`thumbnail.url` 支持 HTTPS 或 `data:image/jpeg;base64,...`、`data:image/png;base64,...`、`data:image/webp;base64,...`。Base64 方案适合扩展已经拿到缩略图，或前端无法直接访问图片站点的场景。客户端按可视行懒加载或解码，缓存行内小图，失败时用文件类型图标填充同一个位置。HTTPS 请求使用客户端图片加载能力，扩展 Cookie 和下载请求 headers 保留在下载链路内。需要鉴权的封面可以由扩展返回小尺寸 Data URL。

建议初始预算为单张内嵌图解码后最多 128 KiB，单次解析合计最多 2 MiB。宿主在解码前检查编码长度，并在解码后检查长度与图像类型。客户端按显示尺寸解码并复用缩略图，超预算时降级到普通图标。封面原图仍可作为独立的可下载文件列出。

## 实施与验收

1. 在 Go 模型和 Flutter API 模型加可选字段，验证 Setting 声明和请求选值序列化。单任务、批量、分组、错误和恢复路径都需要覆盖。
2. 在 `PendingDownload` 保存逐文件覆盖与解析结果级批量值，在解析对话框复用设置控件和文件选择。覆盖适用计数、取消勾选、清除覆盖、条件失效、附件混排以及手机小屏。
3. 在 YouTube 扩展里为画质、音轨和单条内嵌字幕提供候选值，设置封面并消费 `extensionOptions`。验证单视频、播放列表、无字幕、仅一种画质、指定轨道消失与重试。
4. 将 MP4/MP3 切换、动态增加独立字幕和依赖新元数据的场景交给后续的预览更新能力。扩展可根据原始请求和当前选择返回新的文件列表。届时需要定义更换文件后的选中状态、文件身份以及旧响应的取消规则。

本草案采用每个解析结果作为批量作用域、保留显式的单行覆盖，以及独立的 `req.extensionOptions` 字段。若评审后要把批量范围扩大到多条链接，需要先定义跨扩展字段的兼容规则。
