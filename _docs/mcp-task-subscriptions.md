# 用 MCP 原生订阅接收下载结果

设计草案 · [Gopeed #1719](https://github.com/GopeedLab/gopeed/issues/1719) · 供客户端和服务端评审

用户说「把这份报告下载好，完成后帮我总结」。Agent 调用 `create_task` 得到任务 ID，宿主在后台订阅这个任务，当前对话回合就可以结束。下载完成时，宿主读到结果，再决定是否唤醒 Agent。下载过程中无需模型反复调用 `get_task_status`。

**第一版只解决单个下载任务何时有结果。** Gopeed 提供可读、可订阅的资源。宿主负责把任务 ID 和用户交给它的后续工作关联起来，保存等待记录、去重和调度。只支持工具调用的客户端仍可照常下载和查状态。启用 MCP 本身不会让所有客户端自动续接对话。

## 一次下载的交互

```mermaid
sequenceDiagram
    participant A as Agent
    participant H as MCP 宿主
    participant G as Gopeed
    A->>H: 创建下载，完成后总结报告
    H->>G: tools/call · create_task
    G-->>H: id = T1
    H->>G: subscriptions/listen · 订阅 T1 的结果
    G-->>H: acknowledged · 确认接受该 URI
    H->>G: resources/read · 立即读一次
    G-->>H: pending
    H-->>A: 已接管等待，本回合可以结束
    Note over H,G: 暂停和继续时保持订阅，不推送中间状态
    G-->>H: notifications/resources/updated · URI
    H->>G: resources/read · 读取最新结果
    alt 下载成功
        G-->>H: done
        H-->>A: 继续总结报告
    else 下载失败
        G-->>H: error
        H-->>A: 告知下载失败
    else 任务已删除
        G-->>H: Resource not found
        H-->>A: 告知任务已不可用
    end
    H->>G: 关闭订阅流
```

**先订阅，收到确认后立即读一次。** 如果小文件在创建和订阅之间就已下完，这次读取会直接得到 `done`，宿主马上处理，无需再等通知。若先读再订阅，文件可能恰好在两个请求之间下完，客户端就会一直等下去。

## 资源约定

通过 `resources/templates/list` 发布 `gopeed://tasks/{id}/result`，其中 `id` 来自 `create_task` 已有的返回值，也可以是可访问的已有任务 ID。保持工具签名、返回值和 `/mcp` 地址不变。在模板说明和服务器使用说明中写明订阅方法，不在 `resources/list` 枚举所有下载。

**只有下载成功、下载失败或任务被删除时才发送更新通知。** 开始、排队、进度变化、暂停和继续都不发通知。宿主在暂停期间保持订阅，继续下载时无需重新订阅。`pending` 只表示读取时尚无结果。

资源的 MIME 类型为 `application/json`。`resources/read` 返回的 `contents[0].text` 是 JSON 文本，解析后只包含任务 ID 和当前结果。

```json
{"id":"T1","outcome":"done"}
```

| 当前任务状态 | 读取结果 | 等待该任务的宿主如何处理 |
| --- | --- | --- |
| `ready`、`wait`、`running`、`pause` | `pending` | 继续等待。暂停和排队不唤醒 Agent |
| `done` | `done` | 下载已完成，可以结束等待。BT 继续做种不影响此结果 |
| `error` | `error` | 本次尝试失败，结束等待。下载器接受重试请求后，宿主为同一 ID 重新订阅并补读 |
| 任务不存在或已删除 | MCP Resource not found | 清理等待记录，向调用方说明任务已不可用，不能当作成功 |

下载完成以下载器提交的 `done` 状态为准。自动解压等后续处理可能仍在进行。需要解压产物的宿主应另行确认 `extractStatus`。资源不包含下载 URL、请求头、路径或原始错误详情。任务组汇总、逐秒进度和自动解压完成通知留待后续讨论。

这是当前结果的快照。若一个任务在客户端离线时失败、重试并成功，重连后读到的是 `done`。需要逐次追溯的客户端不能依赖此资源还原事件历史。

## 协议示例

按 MCP [2026-07-28 订阅规范](https://modelcontextprotocol.io/specification/2026-07-28/basic/patterns/subscriptions) 和 [资源规范](https://modelcontextprotocol.io/specification/2026-07-28/server/resources) 实现。宿主先通过 `server/discover` 确认协议版本和 `capabilities.resources.subscribe`，并检查模板。没有这些能力时沿用 `get_task_status`，也可以继续使用已有 Webhook。

使用同一个 `POST /mcp`。普通请求仍返回 JSON，只有订阅请求保持 SSE 响应。HTTP 请求沿用 API 鉴权，带上 `Content-Type: application/json`、`Accept: application/json, text/event-stream`、`Mcp-Protocol-Version: 2026-07-28` 和与方法匹配的 `Mcp-Method`。读资源时另带 `Mcp-Name: gopeed://tasks/T1/result`。

宿主打开一条订阅流。示例中的 `7` 标识本次订阅请求，`T1` 标识下载任务。

```json
{
  "jsonrpc": "2.0",
  "id": 7,
  "method": "subscriptions/listen",
  "params": {
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientInfo": {"name": "gopeed-rfc", "version": "1"},
      "io.modelcontextprotocol/clientCapabilities": {}
    },
    "notifications": {
      "resourceSubscriptions": ["gopeed://tasks/T1/result"]
    }
  }
}
```

第一条消息确认实际接受的 URI。宿主检查确认列表中有目标 URI，再进行首次读取。SDK 的订阅函数返回时，确认消息可能尚未到达。

```json
{
  "jsonrpc": "2.0",
  "method": "notifications/subscriptions/acknowledged",
  "params": {
    "_meta": {"io.modelcontextprotocol/subscriptionId": 7},
    "notifications": {"resourceSubscriptions": ["gopeed://tasks/T1/result"]}
  }
}
```

任务成功、失败或被删除时，Gopeed 只向订阅该任务 URI 的客户端发送标准更新通知。宿主根据 URI 重新读取结果，不能把收到通知本身当作下载成功。

```json
{
  "jsonrpc": "2.0",
  "method": "notifications/resources/updated",
  "params": {
    "_meta": {"io.modelcontextprotocol/subscriptionId": 7},
    "uri": "gopeed://tasks/T1/result"
  }
}
```

首次读取和收到更新后的读取使用同一方法，每次分配新的请求 ID。

```json
{
  "jsonrpc": "2.0",
  "id": 8,
  "method": "resources/read",
  "params": {
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientInfo": {"name": "gopeed-rfc", "version": "1"},
      "io.modelcontextprotocol/clientCapabilities": {}
    },
    "uri": "gopeed://tasks/T1/result"
  }
}
```

## 断线与并发

- 宿主在打开订阅前保存等待记录。没有收到确认、确认中缺少目标 URI 或流意外关闭时，重新发现能力，退避重连并在确认后重读。没有原生订阅能力时可由宿主在后台查询，避免让模型循环调用工具。
- 同一等待记录只允许一个读取进行中。读取期间收到更新就标记待重读，若读到 `pending` 且有待处理更新，立即再读一次。宿主只结算一次，忽略已关闭流的迟到消息。用户明确重试后建立新的等待记录。
- 用户取消等待或结果已处理时，宿主关闭对应的 HTTP 流。取消等待不会暂停或删除下载。服务端不持久化订阅，不承诺离线重放。代理需要及时转发 SSE，不能缓冲到响应结束。

## Gopeed 实现落点

1. **复用传输层。** [MCP 服务](../pkg/mcpserver/server.go) 保留 `Stateless: true` 和 `JSONResponse: true`。对支持新协议的请求使用同一个注册过资源模板的 `mcp.Server`，配置 `SubscribeHandler` 和 `UnsubscribeHandler`。旧版无状态请求继续使用原有工具服务，避免向旧协议客户端宣告难以维持的跨请求订阅。沿用 [现有路由](../pkg/rest/server.go) 的 MCP 开关、鉴权和跨源保护。
2. **复用下载器状态。** 订阅与读取使用相同的 URI 解析和访问校验，拒绝空 ID、额外路径、查询参数和通配订阅。读取时调用 `Downloader.RuntimeStatus(id)`，按表映射结果，不另存一份任务状态。已订阅的任务删除后也发送更新，随后读取得到 `mcp.ResourceNotFoundError`。
3. **保留现有监听者。** [Downloader.Listener](../pkg/download/downloader.go) 和 [Service.SubscribeTaskEvents](../pkg/api/events.go) 都只有一个监听槽。在 `Service.emitTaskEvent` 检查完事件和任务非空后、进入现有 `switch` 前，增加可注销的内部观察者。现有 `switch` 会过滤 `finally`，因此需要先把事件类型和任务 ID 传给观察者。保留 Flutter 回调，避免在下载器持锁的回调内查询任务或写网络。
4. **只监听两个[下载器事件](../pkg/download/event.go)。** `EventKeyFinally` 覆盖成功和失败，`EventKeyDelete` 覆盖删除。下载器会先发 `EventKeyDone` 或 `EventKeyError`，再发 `EventKeyFinally`。MCP 忽略前两个事件，避免为同一次下载结果发两次通知。重试回到 `pending` 时不发通知。
5. **按任务 ID 分发。** 只处理已有订阅的任务。用有界队列按活跃 URI 合并待发更新，由后台调用 `Server.ResourceUpdated`。队列容量与允许的活跃 URI 数量匹配，超限拒绝新订阅，慢连接超时断开后由宿主重新订阅。关流、关闭 API 或重启服务时清理对应的订阅和观察者。

## 验证与待评审项

用仓库锁定的 Go SDK v1.7.0、临时 HTTP 服务和模拟任务验证了传输行为。保留现有两个 HTTP 选项，连续 20 轮通过了能力发现、模板发现、普通 JSON 响应、订阅确认、读取 `pending`、按 URI 推送、读取 `done`、关流清理、重订阅后读到已完成结果的检查。

同版本 Go SDK 客户端在 `Unsubscribe` 后立刻复用同一个 `ClientSession` 重新订阅时观察到超时或连接关闭。新建客户端会话后连续 5 轮通过。需要进一步定位客户端取消流程，并验证目标宿主能否在对话回合结束后保持订阅。以上为独立实验，尚未接入真实下载器。

实现阶段应补齐以下集成测试。

- [ ] 文件在订阅之前、确认期间、首次读取期间分别完成。确认必须是流上的首条消息，宿主最终只处理一次。
- [ ] 两个客户端监听同一任务、不同任务和取消其中一个订阅，验证隔离、清理以及 Flutter 通知仍然正常。
- [ ] 开始、排队、进度、暂停和继续期间通知数为零。恢复下载后仍能收到原订阅的结果。
- [ ] 分别模拟 `done → finally` 和 `error → finally`，各触发一次更新。删除时收到更新，回读得到资源不存在。
- [ ] 失败后重新订阅同一 ID，验证重试排队时无推送、重试结束时收到新结果。覆盖 BT 做种、自动解压和断线期间完成。
- [ ] 验证鉴权失败、旧客户端、并发上限、慢客户端、API 关闭和重启。无订阅时不产生轮询或额外的任务状态读取。

下一步需要选定一个实际宿主，验证下载结束后能否恢复用户原先交代的任务。
